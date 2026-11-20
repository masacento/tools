package microblog

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/michimani/gotwi"
	"github.com/michimani/gotwi/tweet/managetweet"
	"github.com/michimani/gotwi/tweet/managetweet/types"
)

func PostTweet(text string) (string, error) {
	accessToken, err := refreshToken("token.json")
	if err != nil {
		return "", err
	}
	log.Println("accessToken:", accessToken)
	in := &gotwi.NewClientWithAccessTokenInput{
		AccessToken: accessToken,
	}

	c, err := gotwi.NewClientWithAccessToken(in)
	if err != nil {
		return "", err
	}

	input := &types.CreateInput{
		Text: gotwi.String(text),
	}

	res, err := managetweet.Create(context.Background(), c, input)
	if err != nil {
		return "", err
	}
	slog.Info("tweeted", "id", gotwi.StringValue(res.Data.ID), "text", gotwi.StringValue(res.Data.Text))

	return gotwi.StringValue(res.Data.ID), nil
}

func refreshToken(path string) (string, error) {
	t, err := readToken(path)
	if err != nil {
		return "", err
	}

	data := url.Values{}
	data.Set("refresh_token", t.RefreshToken)
	data.Set("grant_type", "refresh_token")
	data.Set("client_id", os.Getenv("GOTWI_CLIENT_ID"))
	req, err := http.NewRequest("POST", "https://api.twitter.com/2/oauth2/token", strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}

	req.SetBasicAuth(os.Getenv("GOTWI_CLIENT_ID"), os.Getenv("GOTWI_CLIENT_SECRET"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	err = json.Unmarshal(body, t)
	if err != nil {
		return "", err
	}

	err = writeToken(path, t)
	if err != nil {
		return "", err
	}

	return t.AccessToken, nil
}

type token struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

func readToken(path string) (*token, error) {
	f, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var t token
	err = json.Unmarshal(f, &t)
	if err != nil {
		return nil, err
	}

	return &t, nil
}

func writeToken(path string, t *token) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return json.NewEncoder(f).Encode(t)
}
