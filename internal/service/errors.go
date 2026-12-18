package service

import (
	"errors"
	"fmt"

	"github.com/Sivan757/toolbay/internal/errcode"
)

// Domain sentinel errors re-exported from internal/errcode (plus service-specific compound sentinels)
// so callers across internal/service, internal/notify, and internal/api share a single error taxonomy.
var (
	ErrValidation     = errcode.ErrValidation
	ErrForbidden      = fmt.Errorf("%w: you do not own this tool", errcode.ErrForbidden)
	ErrNotFound       = errcode.ErrNotFound
	ErrConflict       = errcode.ErrConflict
	ErrQuotaExceeded  = errcode.ErrQuotaExceeded
	ErrNotImplemented = errcode.ErrNotImplemented

	ErrUnauthorized    = fmt.Errorf("%w: visitor login required", errcode.ErrUnauthorized)
	ErrVersionConflict = fmt.Errorf("%w: package version already exists", errcode.ErrConflict)
	ErrSunsetRequired  = errors.New("该应用已有使用记录，请先开启 7 天下线冷静期以通知访客导出数据；冷静期结束后可彻底删除")
)
