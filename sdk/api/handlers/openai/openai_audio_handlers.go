package openai

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers"
)

const (
	audioTranscriptionsHandlerType = "openai-audio"
	defaultAudioTranscriptionsModel = "whisper-1"
)

// AudioTranscriptions proxies OpenAI /v1/audio/transcriptions to an openai-compatibility
// provider whose model is configured with `audio: true`. The multipart body is forwarded
// verbatim (the model field is rewritten to the upstream model name); no translation.
func (h *OpenAIAPIHandler) AudioTranscriptions(c *gin.Context) {
	contentType := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Message: fmt.Sprintf("Invalid request: unsupported Content-Type %q, expected multipart/form-data", contentType),
				Type:    "invalid_request_error",
			},
		})
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Message: fmt.Sprintf("Invalid request: %v", err),
				Type:    "invalid_request_error",
			},
		})
		return
	}
	if len(form.File["file"]) == 0 {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Message: "Invalid request: file is required",
				Type:    "invalid_request_error",
			},
		})
		return
	}
	model := strings.TrimSpace(c.PostForm("model"))
	if model == "" {
		model = defaultAudioTranscriptionsModel
	}
	if info := registry.LookupModelInfo(model); info == nil || info.Type != registry.OpenAIAudioModelType {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Message: fmt.Sprintf("Model %s is not supported on /v1/audio/transcriptions. Use a configured openai-compatibility model with audio: true.", model),
				Type:    "invalid_request_error",
			},
		})
		return
	}
	audioReq, upstreamContentType, errBuild := buildOpenAICompatImagesMultipartRequest(form, model, false)
	if errBuild != nil {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Message: fmt.Sprintf("Invalid request: %v", errBuild),
				Type:    "invalid_request_error",
			},
		})
		return
	}
	// The executor reads the outbound Content-Type (multipart boundary) from the request headers.
	c.Request.Header.Set("Content-Type", upstreamContentType)

	switch strings.ToLower(strings.TrimSpace(c.PostForm("response_format"))) {
	case "text", "srt", "vtt":
		c.Header("Content-Type", "text/plain; charset=utf-8")
	default:
		c.Header("Content-Type", "application/json")
	}

	cliCtx, cliCancel := h.GetContextWithCancel(h, c, context.Background())
	stopKeepAlive := h.StartNonStreamingKeepAlive(c, cliCtx)
	// ExecuteImageWithAuthManager sets allowImageModel=true, which is the flag the routing
	// guard (validateImageOnlyModel) also uses to admit openai-audio models on this route.
	resp, upstreamHeaders, errMsg := h.ExecuteImageWithAuthManager(cliCtx, audioTranscriptionsHandlerType, model, audioReq, "")
	stopKeepAlive()
	if errMsg != nil {
		h.WriteErrorResponse(c, errMsg)
		if errMsg.Error != nil {
			cliCancel(errMsg.Error)
		} else {
			cliCancel(nil)
		}
		return
	}
	handlers.WriteUpstreamHeaders(c.Writer.Header(), upstreamHeaders)
	_, _ = c.Writer.Write(resp)
	cliCancel(nil)
}
