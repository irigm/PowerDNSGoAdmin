// Package handlers реализует HTTP API панели и раздачу SPA.
package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"pdns-panel/auth"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// writeJSON отправляет JSON-ответ.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Соединение уже могло закрыться — писать больше некуда.
		_ = err
	}
}

// writeErr отправляет ошибку в едином формате {error, details}.
func writeErr(w http.ResponseWriter, status int, msg string, details any) {
	body := map[string]any{"error": msg}
	if details != nil {
		body["details"] = details
	}
	writeJSON(w, status, body)
}

// urlParam возвращает параметр маршрута chi с декодированием процентов.
func urlParam(r *http.Request, name string) string {
	raw := chi.URLParam(r, name)
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	return raw
}

// decodeBody читает JSON-тело запроса; при ошибке отвечает клиенту и
// возвращает false.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := auth.DecodeJSON(r, dst); err != nil {
		if auth.IsBodyTooLarge(err) {
			writeErr(w, http.StatusRequestEntityTooLarge, "тело запроса слишком большое", nil)
			return false
		}
		writeErr(w, http.StatusBadRequest, "некорректный JSON: "+err.Error(), nil)
		return false
	}
	return true
}

// appError — ошибка с явным HTTP-статусом.
type appError struct {
	status  int
	msg     string
	details any
}

func (e *appError) Error() string { return e.msg }

func errStatus(status int, msg string, details any) error {
	return &appError{status: status, msg: msg, details: details}
}

// errBadRequest создаёт ошибку 400.
func errBadRequest(msg string) error { return errStatus(http.StatusBadRequest, msg, nil) }

// errConflict создаёт ошибку 409.
func errConflict(msg string) error { return errStatus(http.StatusConflict, msg, nil) }

// errUnprocessable создаёт ошибку 422.
func errUnprocessable(msg string) error { return errStatus(http.StatusUnprocessableEntity, msg, nil) }

// errNotFound создаёт ошибку 404.
func errNotFound(msg string) error { return errStatus(http.StatusNotFound, msg, nil) }

// upstreamError помечает ошибку обращения к PowerDNS.
type upstreamError struct{ err error }

func (e *upstreamError) Error() string { return e.err.Error() }
func (e *upstreamError) Unwrap() error { return e.err }

// errUpstream оборачивает ошибку PowerDNS для единой трансляции.
func errUpstream(err error) error { return &upstreamError{err: err} }

// fail транслирует ошибку в HTTP-ответ.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var ve *dnsvalidate.ValidationError
	var ae *appError
	var pe *pdns.Error
	var ue *upstreamError

	switch {
	case err == nil:
		return
	case errors.As(err, &ve):
		writeErr(w, http.StatusUnprocessableEntity, ve.Message, map[string]any{"field": ve.Field})
	case errors.As(err, &ae):
		writeErr(w, ae.status, ae.msg, ae.details)
	case errors.As(err, &ue):
		s.failUpstream(w, r, ue.err)
	case errors.As(err, &pe):
		s.failPDNS(w, r, pe)
	default:
		s.log.Error("request failed",
			"error", err.Error(),
			"path", r.URL.Path,
			"request_id", auth.RequestIDFromContext(r.Context()))
		writeErr(w, http.StatusInternalServerError, "внутренняя ошибка сервера", nil)
	}
}

// failPDNS мапит ошибки PowerDNS в понятные ошибки API.
func (s *Server) failPDNS(w http.ResponseWriter, r *http.Request, pe *pdns.Error) {
	switch pe.StatusCode {
	case http.StatusNotFound:
		writeErr(w, http.StatusNotFound, "объект не найден в PowerDNS", nil)
	case http.StatusConflict:
		writeErr(w, http.StatusConflict, pdnsMessage(pe, "конфликт в PowerDNS"), nil)
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		writeErr(w, http.StatusUnprocessableEntity, pdnsMessage(pe, "PowerDNS отклонил изменения"), nil)
	case http.StatusUnauthorized, http.StatusForbidden:
		s.log.Error("powerdns rejected the api key", "status", pe.StatusCode)
		writeErr(w, http.StatusBadGateway, "PowerDNS отклонил запрос: проверьте api_key", nil)
	default:
		s.log.Error("powerdns upstream error", "status", pe.StatusCode, "message", pe.Message)
		writeErr(w, http.StatusBadGateway, pdnsMessage(pe, "ошибка PowerDNS"), nil)
	}
}

func pdnsMessage(pe *pdns.Error, fallback string) string {
	if pe.Message == "" {
		return fmt.Sprintf("%s (HTTP %d)", fallback, pe.StatusCode)
	}
	return pe.Message
}

// failUpstream транслирует ошибку обращения к PowerDNS: HTTP-ошибка мапится
// через failPDNS, сетевая — в 502, ошибка разбора ответа — в отдельное
// сообщение (иначе она выглядела бы как проблема соединения).
func (s *Server) failUpstream(w http.ResponseWriter, r *http.Request, err error) {
	var pe *pdns.Error
	if errors.As(err, &pe) {
		s.failPDNS(w, r, pe)
		return
	}
	if pdns.IsNetworkError(err) {
		s.log.Warn("powerdns unreachable", "error", err.Error())
		writeErr(w, http.StatusBadGateway, "PowerDNS недоступен: не удалось установить соединение", nil)
		return
	}
	s.log.Error("powerdns response error", "error", err.Error(), "path", r.URL.Path)
	writeErr(w, http.StatusBadGateway, "PowerDNS вернул неожиданный ответ: "+err.Error(), nil)
}
