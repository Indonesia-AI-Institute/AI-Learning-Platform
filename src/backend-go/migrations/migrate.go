// Package migrations owns the database schema: goose SQL files embedded in
// the binary and run by `backend-go migrate` (WP-15, D-033).
//
// 00001_baseline.sql is the schema at the last Alembic revision
// (AlembicHead). A database Alembic brought to that revision is stamped
// with it instead of running it; a database at an older Alembic revision
// is refused, so it is upgraded with the v3.x -migrate image first.
//
// Rules: a new file is NNNNN_<what>.sql with an Up and a Down, and
// model/entities.go changes in the same commit. A released file is never
// edited; a fix is a new file. GORM never creates or alters tables.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed *.sql
var files embed.FS

// AlembicHead is the Alembic revision the baseline was taken from.
const AlembicHead = "c8f3a1d7e5b2"

// VersionTable is goose's version table (its default name).
const VersionTable = "goose_db_version"

// baselineVersion is the version of 00001_baseline.sql.
const baselineVersion = 1

// lockKey is the Postgres advisory lock `migrate` holds while it runs, so
// two runs at once cannot apply the same file twice: the second waits,
// then finds nothing to do. Any fixed number works; this one spells
// "aolpmigr" in ASCII.
const lockKey int64 = 0x616f6c706d696772

// Errors that leave the database untouched.
var (
	ErrOldAlembic = errors.New("database is at an older Alembic revision")
	ErrForeign    = errors.New("database has tables but no version table")
)

// Action is what Run does with the database it finds.
type Action int

const (
	ActionUp            Action = iota + 1 // goose's table exists: apply what is pending
	ActionStamp                           // Alembic head: record the baseline as applied, then up
	ActionFresh                           // empty database: apply every file
	ActionRefuseOld                       // older Alembic revision
	ActionRefuseForeign                   // tables, but neither version table
)

// State is what Run reads from the database before it decides.
type State struct {
	GooseTable      bool
	AlembicTable    bool
	AlembicRevision string // "" when the table is missing or empty
	PublicTables    int    // tables in the public schema
}

// Decide maps a database's state to the action Run takes.
func Decide(s State) Action {
	switch {
	case s.GooseTable:
		return ActionUp
	case s.AlembicTable && s.AlembicRevision == AlembicHead:
		return ActionStamp
	case s.AlembicTable:
		return ActionRefuseOld
	case s.PublicTables == 0:
		return ActionFresh
	default:
		return ActionRefuseForeign
	}
}

// Result says what Run did.
type Result struct {
	Stamped bool     // the baseline was recorded, not run
	Applied []string // files applied, in order
	Version int64    // the database's version afterwards
}

// Files returns the embedded migrations, for goose and the tests.
func Files() fs.FS { return files }

// Latest is the newest embedded migration's version: the version the
// models in this binary were written against.
func Latest() (int64, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, name := range names {
		v, err := versionOf(name)
		if err != nil {
			return 0, err
		}
		latest = max(latest, v)
	}
	if latest == 0 {
		return 0, errors.New("no migrations embedded")
	}
	return latest, nil
}

func versionOf(name string) (int64, error) {
	prefix, _, ok := strings.Cut(path.Base(name), "_")
	if !ok {
		return 0, fmt.Errorf("migration %q: name is not NNNNN_<what>.sql", name)
	}
	v, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("migration %q: name is not NNNNN_<what>.sql", name)
	}
	return v, nil
}

// Open connects for Run with every server NOTICE handed to onNotice. A plain
// sql.Open("pgx") drops them, and some migrations report through NOTICE
// what they changed in the data (00003 names each ID number it suffixed).
func Open(dsn string, onNotice func(msg string)) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		if onNotice != nil {
			onNotice(n.Message)
		}
	}
	return stdlib.OpenDB(*cfg), nil
}

// Run brings the database to the newest embedded migration, holding an
// advisory lock throughout. The refusals change nothing.
func Run(ctx context.Context, db *sql.DB) (Result, error) {
	var res Result
	conn, err := db.Conn(ctx)
	if err != nil {
		return res, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		return res, fmt.Errorf("taking the migration lock: %w", err)
	}
	defer func() {
		// A fresh context: the lock must go even if ctx was cancelled.
		_, _ = conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", lockKey)
	}()

	state, err := readState(ctx, conn)
	if err != nil {
		return res, err
	}
	switch Decide(state) {
	case ActionRefuseOld:
		return res, fmt.Errorf("%w: database is at Alembic revision %q, not %s: upgrade it with "+
			"the v3.x -migrate image first, then run migrate again", ErrOldAlembic,
			state.AlembicRevision, AlembicHead)
	case ActionRefuseForeign:
		return res, fmt.Errorf("%w: the public schema has %d tables but neither %s nor "+
			"alembic_version: this is not this platform's database, nothing was changed",
			ErrForeign, state.PublicTables, VersionTable)
	case ActionStamp:
		if err := stamp(ctx, conn); err != nil {
			return res, fmt.Errorf("stamping the baseline: %w", err)
		}
		res.Stamped = true
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, files,
		goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return res, err
	}
	results, err := provider.Up(ctx)
	for _, r := range results {
		if r.Error == nil {
			res.Applied = append(res.Applied, r.Source.Path)
		}
	}
	if err != nil {
		return res, err
	}
	res.Version, err = provider.GetDBVersion(ctx)
	return res, err
}

func readState(ctx context.Context, conn *sql.Conn) (State, error) {
	var s State
	err := conn.QueryRowContext(ctx, `
		SELECT to_regclass('public.`+VersionTable+`') IS NOT NULL,
		       to_regclass('public.alembic_version') IS NOT NULL,
		       (SELECT count(*) FROM pg_tables WHERE schemaname = 'public')`).
		Scan(&s.GooseTable, &s.AlembicTable, &s.PublicTables)
	if err != nil {
		return s, fmt.Errorf("reading the database's state: %w", err)
	}
	if s.AlembicTable {
		err := conn.QueryRowContext(ctx, "SELECT version_num FROM public.alembic_version LIMIT 1").
			Scan(&s.AlembicRevision)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return s, fmt.Errorf("reading alembic_version: %w", err)
		}
	}
	return s, nil
}

// stamp creates goose's table as goose itself would, and records version 0
// and the baseline as applied, in one transaction. No other row changes.
func stamp(ctx context.Context, conn *sql.Conn) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`CREATE TABLE public.` + VersionTable + ` (
			id integer PRIMARY KEY GENERATED BY DEFAULT AS IDENTITY,
			version_id bigint NOT NULL,
			is_applied boolean NOT NULL,
			tstamp timestamp NOT NULL DEFAULT now()
		)`,
		`INSERT INTO public.` + VersionTable + ` (version_id, is_applied) VALUES (0, true)`,
		fmt.Sprintf(`INSERT INTO public.%s (version_id, is_applied) VALUES (%d, true)`,
			VersionTable, baselineVersion),
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
