package notify

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Sivan757/toolbay/internal/netguard"
)

// ValidateOutboundURL validates a user-supplied webhook URL against SSRF rules.
func ValidateOutboundURL(rawURL string, allowPrivate bool) (string, error) {
	clean, err := netguard.ValidateOutboundURL(rawURL, allowPrivate)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrValidation, err)
	}
	return clean, nil
}

// ValidateFeishuWebhookURL validates a Feishu/Lark custom bot webhook URL against the official domain allowlist.
// When allowPrivate is true (dev/test environments), loopback hosts are also accepted for local mock servers.
func ValidateFeishuWebhookURL(rawURL string, allowPrivate bool) (string, error) {
	clean, err := ValidateOutboundURL(rawURL, allowPrivate)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(clean)
	if err != nil {
		return "", fmt.Errorf("%w: invalid feishu webhook url: %v", ErrValidation, err)
	}
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(u.Hostname()), "."))
	scheme := strings.ToLower(u.Scheme)

	isOfficialHost := host == "open.feishu.cn" || host == "open.larksuite.com"
	isLoopbackTestHost := allowPrivate && (host == "localhost" || netguard.IsLoopbackLiteral(host))

	if !isOfficialHost && !isLoopbackTestHost {
		return "", fmt.Errorf("%w: feishu webhook host %q is not allowed (must be open.feishu.cn or open.larksuite.com)", ErrValidation, host)
	}
	if isOfficialHost {
		if scheme != "https" {
			return "", fmt.Errorf("%w: feishu webhook url must use https://", ErrValidation)
		}
		const hookPrefix = "/open-apis/bot/v2/hook/"
		if !strings.HasPrefix(u.Path, hookPrefix) || strings.Trim(strings.TrimPrefix(u.Path, hookPrefix), "/") == "" {
			return "", fmt.Errorf("%w: feishu webhook path must start with %s<token>", ErrValidation, hookPrefix)
		}
	}
	return u.String(), nil
}
