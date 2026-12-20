package main

import (
	"crypto/rand"
	"crypto/rsa"
	"strings"
	"testing"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/auth"
	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/stretchr/testify/mock"
)

func TestCallbackUserInfo(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const userInfoURL = testIssuer + "/userinfo"
	tests := []struct {
		name       string
		idToken    map[string]any // claims on top of the required ones
		noEndpoint bool
		status     int32 // 200 when not set
		userInfo   string
		want       auth.AuthCallbackResponse
		wantErr    string
	}{
		{
			name:     "claims only in userinfo",
			userInfo: `{"sub":"u1","preferred_username":"alice","name":"Alice","email":"alice@example.com"}`,
			want:     auth.AuthCallbackResponse{Username: "alice", Name: "Alice", Email: "alice@example.com"},
		},
		{
			name:     "userinfo wins, the ID token fills the gaps",
			idToken:  map[string]any{"preferred_username": "old", "email": "alice@example.com"},
			userInfo: `{"sub":"u1","preferred_username":"alice"}`,
			want:     auth.AuthCallbackResponse{Username: "alice", Email: "alice@example.com"},
		},
		{
			name:       "provider without a userinfo endpoint",
			idToken:    map[string]any{"preferred_username": "alice"},
			noEndpoint: true,
			want:       auth.AuthCallbackResponse{Username: "alice"},
		},
		{
			name:     "other subject",
			idToken:  map[string]any{"preferred_username": "alice"},
			userInfo: `{"sub":"u2","preferred_username":"bob"}`,
			wantErr:  "subject",
		},
		{
			name:     "no subject",
			idToken:  map[string]any{"preferred_username": "alice"},
			userInfo: `{"preferred_username":"bob"}`,
			wantErr:  "subject",
		},
		{
			name:    "redirect",
			idToken: map[string]any{"preferred_username": "alice"},
			status:  302,
			wantErr: "status 302",
		},
		{
			name:     "no username in either",
			userInfo: `{"sub":"u1"}`,
			wantErr:  `no "preferred_username" claim`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetHostMocks(t)
			pdk.ResetMock()
			t.Cleanup(pdk.ResetMock)
			pdk.PDKMock.On("GetConfig", "idps").Return(string(mustJSON(t, []idp{{ID: "idp", Issuer: testIssuer, ClientID: testClient}})), true)

			doc := map[string]any{
				"issuer": testIssuer, "authorization_endpoint": testIssuer + "/auth",
				"token_endpoint": testIssuer + "/token", "jwks_uri": testIssuer + "/jwks",
			}
			if !tt.noEndpoint {
				doc["userinfo_endpoint"] = userInfoURL
			}
			host.CacheMock.On("GetBytes", "json:"+testIssuer+"/.well-known/openid-configuration").Return(mustJSON(t, doc), true, nil)
			host.CacheMock.On("GetBytes", "json:"+testIssuer+"/jwks").Return(mustJSON(t, jwks{Keys: []jwk{rsaJWK(key, "k")}}), true, nil)

			now := time.Now()
			claims := map[string]any{
				"iss": testIssuer, "aud": testClient, "nonce": testNonce, "sub": "u1",
				"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
			}
			for k, v := range tt.idToken {
				claims[k] = v
			}
			host.HTTPMock.On("Send", mock.MatchedBy(func(r host.HTTPRequest) bool { return r.URL == testIssuer+"/token" })).
				Return(&host.HTTPResponse{StatusCode: 200, Body: mustJSON(t, map[string]any{
					"id_token": signRSA(t, key, "k", claims), "access_token": "access-123",
				})}, nil)
			status := tt.status
			if status == 0 {
				status = 200
			}
			// Only a request with the access token, and no redirects, gets an answer
			host.HTTPMock.On("Send", mock.MatchedBy(func(r host.HTTPRequest) bool {
				return r.Method == "GET" && r.URL == userInfoURL && r.NoFollowRedirects && r.Headers["Authorization"] == "Bearer access-123"
			})).Return(&host.HTTPResponse{StatusCode: status, Body: []byte(tt.userInfo)}, nil)

			got, err := (&oidcLogin{}).Callback(auth.AuthCallbackRequest{
				LoginID: "idp", CallbackURL: "https://nd.example.com/callback", Query: map[string]string{"code": "c"},
				Keep: string(mustJSON(t, keep{Verifier: "v", Nonce: testNonce})),
			})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.want.Subject = testIssuer + "|u1"
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
