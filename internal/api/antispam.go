package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultPoWDifficulty      = 16
	powChallengeTTL           = 5 * time.Minute
	defaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	maxUsedPoWChallenges      = 4096
)

// AntiSpam provides Cloudflare Turnstile verification and built-in HMAC-signed PoW fallback.
type AntiSpam struct {
	secret             []byte
	turnstileSiteKey   string
	turnstileSecretKey string
	turnstileVerifyURL string
	httpClient         *http.Client

	mu             sync.Mutex
	usedChallenges map[string]time.Time
	nowFunc        func() time.Time
}

// NewAntiSpam constructs an AntiSpam verifier. Turnstile is active only when both keys are set.
func NewAntiSpam(secret, turnstileSiteKey, turnstileSecretKey string) *AntiSpam {
	sec := []byte(strings.TrimSpace(secret))
	if len(sec) == 0 {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		sec = buf
	}
	return &AntiSpam{
		secret:             sec,
		turnstileSiteKey:   strings.TrimSpace(turnstileSiteKey),
		turnstileSecretKey: strings.TrimSpace(turnstileSecretKey),
		turnstileVerifyURL: defaultTurnstileVerifyURL,
		httpClient:         &http.Client{Timeout: 6 * time.Second},
		usedChallenges:     make(map[string]time.Time),
		nowFunc:            time.Now,
	}
}

func (a *AntiSpam) now() time.Time {
	if a != nil && a.nowFunc != nil {
		return a.nowFunc()
	}
	return time.Now()
}

// TurnstileEnabled reports whether both Turnstile site key and secret key are configured.
func (a *AntiSpam) TurnstileEnabled() bool {
	return a != nil && a.turnstileSiteKey != "" && a.turnstileSecretKey != ""
}

// TurnstileSiteKey returns the public Turnstile site key (empty when unconfigured).
func (a *AntiSpam) TurnstileSiteKey() string {
	if a == nil {
		return ""
	}
	return a.turnstileSiteKey
}

// IssuePoWChallenge generates an HMAC-SHA256 signed PoW challenge valid for 5 minutes.
func (a *AntiSpam) IssuePoWChallenge(difficulty int) (string, error) {
	if difficulty <= 0 {
		difficulty = DefaultPoWDifficulty
	}
	if difficulty > 32 {
		difficulty = 32
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return "", err
	}
	exp := a.now().Add(powChallengeTTL).Unix()
	payload := fmt.Sprintf("v1.%d.%d.%s", exp, difficulty, hex.EncodeToString(nonceBytes))
	sig := a.signPayload(payload)
	return payload + "." + sig, nil
}

// VerifyPoW validates the challenge signature, expiry, single-use replay status, and SHA-256 leading zeros.
func (a *AntiSpam) VerifyPoW(challenge, nonce string) error {
	ch := strings.TrimSpace(challenge)
	nn := strings.TrimSpace(nonce)
	if ch == "" || nn == "" {
		return errors.New("请完成安全验证计算")
	}
	if len(nn) > 128 {
		return errors.New("安全验证参数无效")
	}

	dotIdx := strings.LastIndex(ch, ".")
	if dotIdx <= 0 || dotIdx >= len(ch)-1 {
		return errors.New("验证挑战格式无效")
	}
	payload := ch[:dotIdx]
	sigHex := ch[dotIdx+1:]

	gotSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return errors.New("验证挑战签名无效")
	}
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	expectedSig := mac.Sum(nil)
	if !hmac.Equal(gotSig, expectedSig) {
		return errors.New("验证挑战签名校验失败")
	}

	parts := strings.Split(payload, ".")
	if len(parts) != 4 || parts[0] != "v1" || parts[3] == "" {
		return errors.New("验证挑战载荷无效")
	}
	expUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return errors.New("验证挑战时间戳无效")
	}
	diff, err := strconv.Atoi(parts[2])
	if err != nil || diff <= 0 || diff > 32 {
		return errors.New("验证挑战难度无效")
	}

	now := a.now()
	if now.Unix() > expUnix {
		return errors.New("安全验证已过期，请重新获取")
	}

	sum := sha256.Sum256([]byte(ch + ":" + nn))
	if leadingZeroBits(sum[:]) < diff {
		return errors.New("安全验证未通过，请重试")
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.usedChallenges) > 256 {
		for k, expAt := range a.usedChallenges {
			if now.After(expAt) {
				delete(a.usedChallenges, k)
			}
		}
	}
	if _, used := a.usedChallenges[ch]; used {
		return errors.New("验证挑战已被使用，请刷新后重试")
	}
	if len(a.usedChallenges) >= maxUsedPoWChallenges {
		target := maxUsedPoWChallenges * 3 / 4
		for len(a.usedChallenges) > target {
			var oldestKey string
			var oldestExp time.Time
			first := true
			for k, expAt := range a.usedChallenges {
				if first || expAt.Before(oldestExp) {
					oldestKey = k
					oldestExp = expAt
					first = false
				}
			}
			if oldestKey == "" {
				break
			}
			delete(a.usedChallenges, oldestKey)
		}
	}
	a.usedChallenges[ch] = time.Unix(expUnix, 0)
	return nil
}

// VerifyTurnstile validates a Cloudflare Turnstile response token against the siteverify endpoint.
func (a *AntiSpam) VerifyTurnstile(ctx context.Context, token, remoteIP string) error {
	if !a.TurnstileEnabled() {
		return errors.New("turnstile is not configured")
	}
	tok := strings.TrimSpace(token)
	if tok == "" {
		return errors.New("请完成人机验证")
	}

	form := url.Values{}
	form.Set("secret", a.turnstileSecretKey)
	form.Set("response", tok)
	if ip := strings.TrimSpace(remoteIP); ip != "" {
		form.Set("remoteip", ip)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.turnstileVerifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("构造人机验证请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("人机验证服务请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return fmt.Errorf("读取人机验证响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("人机验证服务异常 (HTTP %d)", resp.StatusCode)
	}

	var parsed struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("解析人机验证响应失败: %w", err)
	}
	if !parsed.Success {
		if len(parsed.ErrorCodes) > 0 {
			return fmt.Errorf("人机验证未通过: %s", strings.Join(parsed.ErrorCodes, ", "))
		}
		return errors.New("人机验证未通过，请重试")
	}
	return nil
}

func (a *AntiSpam) signPayload(payload string) string {
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func leadingZeroBits(b []byte) int {
	count := 0
	for _, by := range b {
		if by == 0 {
			count += 8
			continue
		}
		count += bits.LeadingZeros8(by)
		break
	}
	return count
}
