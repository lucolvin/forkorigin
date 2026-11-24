package license

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Result struct {
	SPDXID         string  `json:"spdx_id"`
	MatchedLicense string  `json:"matched_license"`
	Confidence     float32 `json:"confidence"`
}

type Detector struct {
	licenseeURL string
	useHTTP     bool
}

func New(licenseeURL string) *Detector {
	return &Detector{
		licenseeURL: strings.TrimSuffix(licenseeURL, "/"),
		useHTTP:     licenseeURL != "" && strings.HasPrefix(licenseeURL, "http"),
	}
}

type licenseeResponse struct {
	Matches []struct {
		Score   float64 `json:"score"`
		License struct {
			SpdxID string `json:"spdx_id"`
			Name   string `json:"name"`
			Key    string `json:"key"`
		} `json:"license"`
	} `json:"matches"`
}

func (d *Detector) Detect(ctx context.Context, content []byte) (Result, error) {
	if d.useHTTP {
		return d.detectHTTP(ctx, content)
	}
	return d.detectCLI(ctx, content)
}

func (d *Detector) detectCLI(ctx context.Context, content []byte) (Result, error) {
	cmd := exec.CommandContext(ctx, "licensee", "detect", "--stdin")
	cmd.Stdin = bytes.NewReader(content)
	out, err := cmd.Output()
	if err != nil {
		// fallback: write temp file approach via licensee without --stdin
		return d.detectCLITempFile(ctx, content)
	}
	if result, perr := parseLicenseeJSON(out); perr == nil && result.SPDXID != "NOASSERTION" {
		return result, nil
	}
	key := strings.TrimSpace(string(out))
	if key != "" && !isUnknown(key) {
		spdx, matched := NormalizeSPDX(key, key)
		return Result{SPDXID: spdx, MatchedLicense: matched, Confidence: 1}, nil
	}
	return Result{SPDXID: "NOASSERTION"}, nil
}

func (d *Detector) detectCLITempFile(ctx context.Context, content []byte) (Result, error) {
	tmp, err := os.CreateTemp("", "license-*.txt")
	if err != nil {
		return Result{SPDXID: "NOASSERTION"}, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		return Result{SPDXID: "NOASSERTION"}, err
	}
	tmp.Close()

	cmd := exec.CommandContext(ctx, "licensee", "detect", tmp.Name())
	out, err := cmd.Output()
	if err != nil {
		return Result{SPDXID: "NOASSERTION"}, fmt.Errorf("licensee cli: %w", err)
	}
	key := strings.TrimSpace(string(out))
	if key != "" && !isUnknown(key) {
		spdx, matched := NormalizeSPDX(key, key)
		return Result{SPDXID: spdx, MatchedLicense: matched, Confidence: 1}, nil
	}
	return Result{SPDXID: "NOASSERTION"}, nil
}

func (d *Detector) detectHTTP(ctx context.Context, content []byte) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.licenseeURL+"/detect", bytes.NewReader(content))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "text/plain")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return d.detectCLI(ctx, content)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Result{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return d.detectCLI(ctx, content)
	}
	return parseLicenseeJSON(body)
}

func parseLicenseeJSON(data []byte) (Result, error) {
	var lr licenseeResponse
	if err := json.Unmarshal(data, &lr); err != nil {
		// licensee detect --json returns a single match object in some versions
		var single struct {
			Score   float64 `json:"score"`
			License struct {
				SpdxID string `json:"spdx_id"`
				Name   string `json:"name"`
				Key    string `json:"key"`
			} `json:"license"`
		}
		if err2 := json.Unmarshal(data, &single); err2 != nil {
			return Result{SPDXID: "NOASSERTION"}, nil
		}
		return resultFromMatch(single.Score, single.License.SpdxID, single.License.Name, single.License.Key), nil
	}
	if len(lr.Matches) == 0 {
		return Result{SPDXID: "NOASSERTION"}, nil
	}
	m := lr.Matches[0]
	return resultFromMatch(m.Score, m.License.SpdxID, m.License.Name, m.License.Key), nil
}

func resultFromMatch(score float64, spdxID, name, key string) Result {
	if spdxID == "" {
		spdxID = key
	}
	if name == "" {
		name = key
	}
	if strings.EqualFold(spdxID, "NOASSERTION") && strings.EqualFold(key, "other") {
		spdxID = "Other"
	}
	spdxID, name = NormalizeSPDX(spdxID, name)
	return Result{
		SPDXID:         spdxID,
		MatchedLicense: name,
		Confidence:     float32(score),
	}
}
