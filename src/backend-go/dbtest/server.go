package dbtest

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
)

// Server listens as a PostgreSQL for code that opens its own connections
// (utils.InitDB, migrations.Open, main) and returns its URL. A statement is
// answered by the first step it matches, in any order and any number of
// times; one that matches none succeeds without rows.
func Server(t testing.TB, steps ...Step) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c, steps)
		}
	}()
	return "postgres://test:test@" + l.Addr().String() + "/test?sslmode=disable"
}

// Notice makes a Server's step send this NOTICE first.
func (s Step) Notice(msg string) Step { s.notice = msg; return s }

type session struct {
	*pgproto3.Backend
	steps  []Step
	status byte // the transaction status, as PostgreSQL reports it
}

// serve speaks the part of the protocol pgx uses, until the client leaves.
func serve(c net.Conn, steps []Step) {
	defer c.Close()
	s := &session{Backend: pgproto3.NewBackend(c, c), steps: steps, status: 'I'}
	_, err := s.ReceiveStartupMessage()
	s.Send(&pgproto3.AuthenticationOk{})
	// What pgx asks for before it uses the simple protocol.
	s.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
	s.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
	s.Send(&pgproto3.ReadyForQuery{TxStatus: s.status})
	prepared := map[string]string{}
	var bound string
	var formats []int16
	for err == nil {
		_ = s.Flush() // a client that left shows on the next Receive
		var msg pgproto3.FrontendMessage
		msg, err = s.Receive()
		switch m := msg.(type) {
		case *pgproto3.Parse:
			prepared[m.Name] = m.Query
			s.Send(&pgproto3.ParseComplete{})
		case *pgproto3.Describe:
			sql := bound
			if m.ObjectType == 'S' {
				sql = prepared[m.Name]
				s.Send(&pgproto3.ParameterDescription{ParameterOIDs: make([]uint32, params(sql))})
			}
			s.describe(s.step(sql), formats)
		case *pgproto3.Bind:
			bound, formats = prepared[m.PreparedStatement], m.ResultFormatCodes
			s.Send(&pgproto3.BindComplete{})
		case *pgproto3.Execute:
			s.run(bound, formats)
		case *pgproto3.Query:
			s.describe(s.step(m.String), nil)
			s.run(m.String, nil)
			s.Send(&pgproto3.ReadyForQuery{TxStatus: s.status})
		case *pgproto3.Close:
			s.Send(&pgproto3.CloseComplete{})
		case *pgproto3.Sync:
			s.Send(&pgproto3.ReadyForQuery{TxStatus: s.status})
		}
	}
}

func (s *session) step(sql string) Step {
	for _, st := range s.steps {
		if Match(st.sql, sql) == nil {
			return st
		}
	}
	return Step{kind: exec}
}

var placeholder = regexp.MustCompile(`\$(\d+)`)

func params(sql string) int {
	n := 0
	for _, m := range placeholder.FindAllStringSubmatch(sql, -1) {
		i, _ := strconv.Atoi(m[1])
		n = max(n, i)
	}
	return n
}

var types = pgtype.NewMap()

func (s *session) describe(st Step, formats []int16) {
	cols := columns(st.rows)
	if len(cols) == 0 {
		s.Send(&pgproto3.NoData{})
		return
	}
	d := &pgproto3.RowDescription{}
	for i, c := range cols {
		d.Fields = append(d.Fields, pgproto3.FieldDescription{Name: []byte(c), DataTypeOID: oid(st.rows, c), DataTypeSize: -1,
			TypeModifier: -1, Format: format(formats, i)})
	}
	s.Send(d)
}

// oid is the type of a column's first value that is not nil, else text.
func oid(rows []Row, col string) uint32 {
	for _, r := range rows {
		if t, ok := types.TypeForValue(value(r[col])); ok {
			return t.OID
		}
	}
	return pgtype.TextOID
}

// format is column i's result format: one code for all, or one for each.
func format(formats []int16, i int) int16 {
	switch len(formats) {
	case 0:
		return pgtype.TextFormatCode
	case 1:
		return formats[0]
	}
	return formats[i]
}

// run answers sql: its notice, then its error, or its rows and tag.
func (s *session) run(sql string, formats []int16) {
	st := s.step(sql)
	if st.notice != "" {
		s.Send(&pgproto3.NoticeResponse{Severity: "NOTICE", Code: "00000", Message: st.notice})
	}
	if st.err != nil {
		code := "XX000"
		if pg := (*pgconn.PgError)(nil); errors.As(st.err, &pg) {
			code = pg.Code
		}
		s.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: code, Message: st.err.Error()})
		return
	}
	cols := columns(st.rows)
	for _, r := range st.rows {
		d := &pgproto3.DataRow{}
		for i, c := range cols {
			b, _ := types.Encode(oid(st.rows, c), format(formats, i), value(r[c]), nil) // nil for NULL
			d.Values = append(d.Values, b)
		}
		s.Send(d)
	}
	verb, _, _ := strings.Cut(strings.ToUpper(strings.TrimSpace(sql)), " ")
	switch verb {
	case "BEGIN":
		s.status = 'T'
	case "COMMIT", "ROLLBACK":
		s.status = 'I'
	}
	s.Send(&pgproto3.CommandComplete{CommandTag: []byte(verb + " " + strconv.FormatInt(max(st.n, int64(len(st.rows))), 10))})
}
