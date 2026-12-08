package pairing

import (
	"context"
	"testing"
	"time"
)

type fakeBackend struct {
	response CodeResponse
	status   StatusResponse
}

func (b fakeBackend) RequestCode(context.Context, CodeRequest) (CodeResponse, error) {
	return b.response, nil
}
func (b fakeBackend) CheckStatus(context.Context, StatusRequest) (StatusResponse, error) {
	return b.status, nil
}

func TestUnavailablePairingDoesNotInventCodes(t *testing.T) {
	p := New(nil, CodeRequest{DeviceID: "device"})
	if s := p.Snapshot(); s.Status != Unavailable || s.Code != "" {
		t.Fatal(s)
	}
	if err := p.Request(context.Background()); err == nil {
		t.Fatal("backend absence ignored")
	}
}
func TestBackendCodeExpirationAndPairedState(t *testing.T) {
	now := time.Now().UTC()
	p := New(fakeBackend{response: CodeResponse{PairingID: "pair-1", Code: "123456", ExpiresAt: now.Add(time.Minute)}, status: StatusResponse{Status: Paired}}, CodeRequest{DeviceID: "device"})
	if err := p.Request(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := p.Snapshot(); s.Status != CodeReady || s.Code != "123456" {
		t.Fatal(s)
	}
	if err := p.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := p.Snapshot(); s.Status != Paired || s.Code != "" {
		t.Fatal(s)
	}
	p = New(fakeBackend{response: CodeResponse{PairingID: "pair-1", Code: "123456", ExpiresAt: now.Add(time.Minute)}}, CodeRequest{})
	p.now = func() time.Time { return now }
	if err := p.Request(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.now = func() time.Time { return now.Add(2 * time.Minute) }
	if s := p.Snapshot(); s.Status != Expired || s.Code != "" {
		t.Fatal(s)
	}
}
func TestRejectsBackendCodesOutsideContract(t *testing.T) {
	for _, r := range []CodeResponse{{PairingID: "p", Code: "local", ExpiresAt: time.Now().Add(time.Minute)}, {PairingID: "p", Code: "123456", ExpiresAt: time.Now().Add(6 * time.Minute)}} {
		p := New(fakeBackend{response: r}, CodeRequest{})
		if err := p.Request(context.Background()); err == nil {
			t.Fatal("accepted invalid backend code")
		}
		if p.Snapshot().Code != "" {
			t.Fatal("invalid code exposed")
		}
	}
}
