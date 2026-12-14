// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package systemnotification

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	"infinitechatgo/service/offline/api/internal/logic/systemnotification"
	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"
)

func MarkAsReadBatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.MarkAsReadBatchReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := systemnotification.NewMarkAsReadBatchLogic(r.Context(), svcCtx)
		resp, err := l.MarkAsReadBatch(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
