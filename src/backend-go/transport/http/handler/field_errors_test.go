package handler

import (
	"errors"
	"reflect"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AS-1: a taken email or ID number is a 422 at body.<field> with the PRD's
// text, so the form shows it under the field.
func TestFieldErrorsAre422(t *testing.T) {
	cases := []struct {
		name string
		in   service.FieldErrors
		want [][]any
	}{
		{"email", service.FieldErrors{{Field: "email", Msg: service.MsgTaken}}, [][]any{{"body", "email"}}},
		{"both", service.FieldErrors{{Field: "email", Msg: service.MsgTaken}, {Field: "id_number", Msg: service.MsgTaken}},
			[][]any{{"body", "email"}, {"body", "id_number"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ve *utils.ValidationError
			if !errors.As(serviceError(c.in, 400), &ve) {
				t.Fatalf("not a validation error")
			}
			var locs [][]any
			for _, d := range ve.Errors {
				if d.Msg != service.MsgTaken {
					t.Fatalf("msg %q", d.Msg)
				}
				locs = append(locs, d.Loc)
			}
			if !reflect.DeepEqual(locs, c.want) {
				t.Fatalf("locs %v, want %v", locs, c.want)
			}
		})
	}
}
