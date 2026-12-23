package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// Flow 9 (D-043 Q-c, plan Q-3): a newly chosen connection must have passed
// its test; one a job already has is not checked again.
func TestSaveRequiresTestedConnection(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		already bool // the chat model already uses it
		wantErr string
	}{
		{"connected, newly chosen", model.ConnConnected, false, ""},
		{"not tested, newly chosen", model.ConnNotTested, false, MsgConnNotTested},
		{"unreachable, newly chosen", model.ConnUnreachable, false, MsgConnNotTested},
		{"not tested, already in use: not re-checked", model.ConnNotTested, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			conn := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			f.repo.conns[0].Status = c.status
			id := conn.ID
			if c.already {
				f.repo.settings.ChatConnectionID, f.repo.settings.ChatModel = &id, strp("m1")
			}
			_, err := f.svc.Save(context.Background(), f.admin, SettingsInput{Chat: &ChatInput{
				ConnectionID: &id, Model: strp("m1"), Temperature: 0.5, MaxTokens: 1024}})
			if c.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !isValue(err, c.wantErr) || !IsAISettingsInputError(c.wantErr) {
				t.Fatalf("err = %v, want 422 %q", err, c.wantErr)
			}
		})
	}
}

// Plan Q-3: editing the type, address or key of a connection a model uses
// tests it on save: a pass keeps it Connected, a failure saves nothing; a
// rename needs no test; a connection no model uses is Not tested.
func TestEditInUseConnection(t *testing.T) {
	cases := []struct {
		name       string
		inUse      bool
		in         ConnectionInput
		testErr    error
		wantErr    string
		wantStatus string
		wantFields []string
		wantKey    string
	}{
		{name: "in use, rename only: no test", inUse: true, in: ConnectionInput{Type: llm.TypeOpenAI, Name: "Renamed"},
			wantStatus: model.ConnConnected, wantFields: []string{"name"}, wantKey: "sk-original-1234"},
		{name: "in use, new key, test passes", inUse: true,
			in:         ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", APIKey: strp("sk-replaced-5678")},
			wantStatus: model.ConnConnected, wantFields: []string{"api_key", "test"}, wantKey: "sk-replaced-5678"},
		{name: "in use, new key, test fails: nothing written", inUse: true,
			in:      ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", APIKey: strp("sk-wrong-0000")},
			testErr: errors.New("401"), wantErr: "The test failed, so the change was not saved"},
		{name: "not in use, new key: not tested", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", APIKey: strp("sk-replaced-5678")},
			wantStatus: model.ConnNotTested, wantFields: []string{"api_key"}, wantKey: "sk-replaced-5678"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			main := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			f.repo.conns[0].Status = model.ConnConnected
			if c.inUse {
				id := main.ID
				f.repo.settings.ChatConnectionID, f.repo.settings.ChatModel = &id, strp("m1")
			}
			f.repo.audits = nil
			f.testErr = c.testErr
			got, err := f.svc.UpdateConnection(context.Background(), f.admin, main.ID, c.in)
			if c.wantErr != "" {
				ce, ok := err.(*ConflictError)
				if !ok || !strings.Contains(ce.Msg, c.wantErr) || !strings.Contains(ce.Msg, "Main still serves Chat model") {
					t.Fatalf("err = %v, want 409 %q", err, c.wantErr)
				}
				if len(f.repo.audits) != 0 || f.repo.conns[0].Status != model.ConnConnected {
					t.Fatal("a refused edit was written")
				}
				key, _ := f.box.Open(f.repo.conns[0].APIKeyEnc)
				if key != "sk-original-1234" {
					t.Fatalf("stored key changed to %q", key)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			key, _ := f.box.Open(got.APIKeyEnc)
			if got.Status != c.wantStatus || key != c.wantKey || !reflect.DeepEqual(f.repo.audits[0].Fields, c.wantFields) {
				t.Fatalf("status %q key %q audit %v", got.Status, key, f.repo.audits)
			}
		})
	}
}
