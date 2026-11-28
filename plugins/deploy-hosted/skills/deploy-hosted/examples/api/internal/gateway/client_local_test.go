package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

func localEnv(extra map[string]string) func(string) string {
	return func(k string) string {
		if k == "ALBITOR_LOCAL" {
			return "1"
		}
		return extra[k]
	}
}

func TestLocalOpenAnswersWithoutAURLAndRefusesOnALambda(t *testing.T) {
	c, err := Open(localEnv(nil))
	if err != nil || !c.Local() {
		t.Fatalf("Open under ALBITOR_LOCAL=1 = %v, %v", c, err)
	}
	if _, err := Open(localEnv(map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "f"})); err == nil {
		t.Error("the local stand-in started on a deployed function")
	}
}

func TestLocalCallRunsTheRegisteredStandIn(t *testing.T) {
	c, _ := Open(localEnv(nil))
	c.StandIn("translate", "TranslateText", func(_ context.Context, req json.RawMessage) (any, error) {
		var in struct{ Text string }
		_ = json.Unmarshal(req, &in)
		return map[string]string{"TranslatedText": "[local] " + in.Text}, nil
	})
	var out struct{ TranslatedText string }
	if err := c.Call(context.Background(), "translate", "TranslateText", map[string]string{"Text": "hello"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.TranslatedText != "[local] hello" {
		t.Errorf("TranslatedText = %q", out.TranslatedText)
	}
}

func TestLocalCallWithNoStandInNamesTheOperation(t *testing.T) {
	c, _ := Open(localEnv(nil))
	err := c.Call(context.Background(), "textract", "StartDocumentAnalysis", nil, nil)
	var ge *Error
	if !errors.As(err, &ge) || ge.Status != http.StatusNotImplemented || ge.Code != CodeNoLocalStandIn {
		t.Fatalf("err = %v, want 501 %s", err, CodeNoLocalStandIn)
	}
	if Unavailable(err) {
		t.Error("a missing stand-in reads as the feature being unavailable; it is a build defect")
	}
}

func TestLocalUploadSlotKeepsTheBytesForAStandIn(t *testing.T) {
	c, _ := Open(localEnv(nil))
	slot, err := c.CreateUploadSlot(context.Background(), "transcribe", "audio/mpeg", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Upload(context.Background(), slot, []byte("audio")); err != nil {
		t.Fatal(err)
	}
	if b, ok := c.LocalUpload(slot.Handle); !ok || string(b) != "audio" {
		t.Errorf("LocalUpload = %q, %v", b, ok)
	}
	if err := c.Upload(context.Background(), slot, make([]byte, 2048)); err == nil {
		t.Error("an upload over the slot's size was accepted")
	}
}

func TestStandInIsANoOpOnADeployedClient(t *testing.T) {
	c := &Client{}
	c.StandIn("translate", "TranslateText", nil) // must not panic or register
	if _, ok := c.LocalUpload("x"); ok {
		t.Error("a deployed client answered LocalUpload")
	}
}
