package legacymarketing

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var audienceID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type Client struct {
	listsURL      string
	authorization string
	http          *http.Client
	mu            sync.Mutex
	audience      string
}

type Contact struct {
	Email, FirstName, LastName, Account, Language string
}

// NewClient accepts the Basic credential already encoded in Tomcat's mailchimp.key.
func NewClient(baseURL, basicKey, audience string) (*Client, error) {
	if baseURL == "" && basicKey == "" && audience == "" {
		return nil, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Scheme != "https" || base.Hostname() == "" || base.User != nil ||
		base.ForceQuery || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("GO_LEGACY_MAILCHIMP_URL must be an HTTPS base URL")
	}
	credential, err := base64.StdEncoding.Strict().DecodeString(basicKey)
	username, key, found := strings.Cut(string(credential), ":")
	if err != nil || !found || username == "" || key == "" || strings.ContainsAny(basicKey, "\r\n") {
		return nil, errors.New("GO_LEGACY_MAILCHIMP_BASIC_KEY must contain a Base64-encoded user:API-key credential")
	}
	if audience != "" && !audienceID.MatchString(audience) {
		return nil, errors.New("invalid GO_LEGACY_MAILCHIMP_AUDIENCE_ID")
	}
	return &Client{
		listsURL: strings.TrimRight(base.String(), "/") + "/3.0/lists", authorization: "Basic " + basicKey,
		audience: audience,
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (client *Client) Subscribe(ctx context.Context, contact Contact, serverURL, source string) {
	contact.Email = strings.TrimSpace(contact.Email)
	if client == nil || contact.Email == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := client.subscribe(ctx, contact, serverURL, source)
	if err != nil {
		log.Printf("[mailchimp] %s subscription failed: %v", source, err)
	}
}

func (client *Client) subscribe(ctx context.Context, contact Contact, serverURL, source string) error {
	list, err := client.listURL(ctx)
	if err != nil {
		return err
	}
	type member struct {
		EmailAddress string            `json:"email_address"`
		EmailType    string            `json:"email_type"`
		Status       string            `json:"status"`
		Language     string            `json:"language,omitempty"`
		MergeFields  map[string]string `json:"merge_fields"`
		Tags         []string          `json:"tags"`
	}
	body := struct {
		Members        []member `json:"members"`
		UpdateExisting bool     `json:"update_existing"`
	}{Members: []member{{
		EmailAddress: contact.Email, EmailType: "html", Status: "subscribed", Language: strings.TrimSpace(contact.Language),
		MergeFields: map[string]string{
			"FNAME": strings.TrimSpace(contact.FirstName), "LNAME": strings.TrimSpace(contact.LastName),
			"ACCOUNT": strings.TrimSpace(contact.Account), "SERVER": serverURL,
		},
		Tags: []string{source},
	}}}
	var result struct {
		Created int `json:"total_created"`
	}
	if err := client.request(ctx, http.MethodPost, list, body, &result); err != nil {
		return err
	}
	if result.Created != 1 {
		return errors.New("API did not create the member")
	}
	return nil
}

func (client *Client) Tag(ctx context.Context, email, tag string) {
	email = strings.TrimSpace(email)
	if client == nil || email == "" || tag == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	list, err := client.listURL(ctx)
	if err == nil {
		digest := md5.Sum([]byte(strings.ToLower(email)))
		location := list + "/members/" + hex.EncodeToString(digest[:]) + "/tags"
		body := map[string][]map[string]string{"tags": {{"name": tag, "status": "active"}}}
		err = client.request(ctx, http.MethodPost, location, body, nil)
	}
	if err != nil {
		log.Printf("[mailchimp] status tag failed: %v", err)
	}
}

func (client *Client) listURL(ctx context.Context) (string, error) {
	client.mu.Lock()
	id := client.audience
	client.mu.Unlock()
	if id != "" {
		return client.listsURL + "/" + id, nil
	}
	var result struct {
		Lists []struct{ ID string } `json:"lists"`
	}
	if err := client.request(ctx, http.MethodGet, client.listsURL+"?count=1", nil, &result); err != nil {
		return "", err
	}
	if len(result.Lists) == 0 || !audienceID.MatchString(result.Lists[0].ID) {
		return "", errors.New("API did not return a valid audience")
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if client.audience == "" {
		client.audience = result.Lists[0].ID
	}
	return client.listsURL + "/" + client.audience, nil
}

func (client *Client) request(ctx context.Context, method, location string, body, result any) error {
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return errors.New("cannot encode API request")
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, location, bytes.NewReader(data))
	if err != nil {
		return errors.New("cannot build API request")
	}
	req.Header.Set("Authorization", client.authorization)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.http.Do(req)
	if err != nil {
		return errors.New("API request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("API returned HTTP %d", resp.StatusCode)
	}
	if result != nil && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result) != nil {
		return errors.New("invalid API response")
	}
	return nil
}
