package httpapi

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

const minGzipBytes = 256

type gzipResponseWriter struct {
	http.ResponseWriter
	writer      *gzip.Writer
	wroteHeader bool
	compressing bool
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if status < http.StatusOK || status == http.StatusNoContent || status == http.StatusNotModified {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if shouldCompressContentType(w.Header().Get("Content-Type")) {
		length, err := strconv.Atoi(w.Header().Get("Content-Length"))
		if err != nil || length >= minGzipBytes {
			w.compressing = true
			w.Header().Del("Content-Length")
			w.Header().Set("Content-Encoding", "gzip")
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *gzipResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if !w.compressing {
		return w.ResponseWriter.Write(data)
	}
	return w.writer.Write(data)
}

func (w *gzipResponseWriter) Close() error {
	if !w.compressing {
		return nil
	}
	return w.writer.Close()
}

func (s *Server) gzipResponses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Add("Vary", "Accept-Encoding")
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Add("Vary", "Accept-Encoding")
		if r.Header.Get("Range") != "" || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}

		response := &gzipResponseWriter{
			ResponseWriter: w,
			writer:         gzip.NewWriter(w),
		}
		defer response.Close()
		next.ServeHTTP(response, r)
	})
}

func shouldCompressContentType(value string) bool {
	contentType := strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
	if contentType == "" {
		return false
	}
	if strings.HasPrefix(contentType, "text/") {
		return true
	}
	switch contentType {
	case "application/json",
		"application/javascript",
		"application/manifest+json",
		"application/xml",
		"image/svg+xml":
		return true
	}
	return strings.HasSuffix(contentType, "+json") || strings.HasSuffix(contentType, "+xml")
}

func acceptsGzip(header string) bool {
	for _, value := range strings.Split(header, ",") {
		parts := strings.Split(value, ";")
		if !strings.EqualFold(strings.TrimSpace(parts[0]), "gzip") {
			continue
		}
		for _, parameter := range parts[1:] {
			keyValue := strings.SplitN(strings.TrimSpace(parameter), "=", 2)
			if len(keyValue) != 2 ||
				!strings.EqualFold(strings.TrimSpace(keyValue[0]), "q") {
				continue
			}
			quality, err := strconv.ParseFloat(strings.TrimSpace(keyValue[1]), 64)
			if err == nil && quality <= 0 {
				return false
			}
		}
		return true
	}
	return false
}
