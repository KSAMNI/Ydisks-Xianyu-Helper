package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	orderapp "xianyu-go/internal/application/orders"
	"xianyu-go/internal/auth"
)

// orderReviewGiftResponse 是明确人工赠品操作的具名响应，不返回发送内容或卡密。
type orderReviewGiftResponse struct {
	// Started 是本次实际取得执行权的规则数量。
	Started int `json:"started"`
	// Queued 表示已取得执行权且包含延迟动作。
	Queued bool `json:"queued"`
}

// sendOrderReviewGift 为 s 处理 r 的明确人工补发操作，w 返回具名结果；不伪造平台评价事件。
func (s *Server) sendOrderReviewGift(w http.ResponseWriter, r *http.Request) {
	// session 是已通过路由鉴权的操作者身份，应用继续核对订单归属。
	session := auth.SessionFromContext(r.Context())
	// result、giftErr 是既有幂等运行结果和业务拒绝原因，不输出底层载荷。
	result, giftErr := s.orders().SendReviewGift(r.Context(), session.UserID, chi.URLParam(r, "order_id"))
	switch {
	case errors.Is(giftErr, orderapp.ErrNotFound), errors.Is(giftErr, orderapp.ErrForbidden):
		writeErr(w, http.StatusNotFound, "订单不存在")
	case errors.Is(giftErr, orderapp.ErrReviewGiftAlreadySent):
		writeErr(w, http.StatusConflict, "该订单赠品已处理或结果待核对，不会重复发送")
	case errors.Is(giftErr, orderapp.ErrReviewGiftRetryPending):
		writeErr(w, http.StatusConflict, "既有失败运行等待恢复处理，不会人工重复发送")
	case errors.Is(giftErr, orderapp.ErrReviewGiftNotEligible):
		writeErr(w, http.StatusConflict, "订单或账号当前不满足补发条件，请核对状态与停用设置")
	case errors.Is(giftErr, orderapp.ErrReviewGiftNoRule):
		writeErr(w, http.StatusBadRequest, "未匹配到启用的评价赠品规则")
	case giftErr != nil:
		writeErr(w, http.StatusInternalServerError, "补发评价赠品失败，请在规则日志核对结果")
	default:
		writeJSON(w, http.StatusOK, orderReviewGiftResponse{Started: result.Started, Queued: result.Queued})
	}
}
