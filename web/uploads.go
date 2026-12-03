package web

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
)

// UploadLimits limita o corpo multipart, cada arquivo e os arquivos recebidos.
// MemoryBytes é o limite de arquivo mantido em memória pelo leitor multipart.
type UploadLimits struct {
	BodyBytes   int64
	FileBytes   int64
	MemoryBytes int64
	MaxFiles    int
}

// Middleware deixa os arquivos disponíveis em Request.MultipartForm até o fim
// do handler. Registre antes de qualquer middleware que leia o multipart.
func (limits UploadLimits) Middleware(next http.Handler) http.Handler {
	if limits.BodyBytes <= 0 || limits.FileBytes <= 0 || limits.MemoryBytes < 0 || limits.MaxFiles <= 0 {
		panic("web: limites de upload inválidos")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "multipart/form-data" {
			http.Error(w, "Formato de upload não aceito", http.StatusUnsupportedMediaType)
			return
		}
		if r.MultipartForm != nil {
			http.Error(w, "Multipart já processado", http.StatusInternalServerError)
			return
		}
		if r.ContentLength > limits.BodyBytes {
			uploadTooLarge(w)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limits.BodyBytes)
		err = r.ParseMultipartForm(limits.MemoryBytes)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		if err == nil {
			_, err = io.Copy(io.Discard, r.Body)
		}
		if err != nil {
			var maxBytes *http.MaxBytesError
			if errors.As(err, &maxBytes) || errors.Is(err, multipart.ErrMessageTooLarge) {
				uploadTooLarge(w)
			} else {
				http.Error(w, "Multipart inválido", http.StatusBadRequest)
			}
			return
		}
		count := 0
		for _, group := range r.MultipartForm.File {
			count += len(group)
			if count > limits.MaxFiles {
				uploadTooLarge(w)
				return
			}
			for _, file := range group {
				if file.Size > limits.FileBytes {
					uploadTooLarge(w)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func uploadTooLarge(w http.ResponseWriter) {
	http.Error(w, "Limite de upload excedido", http.StatusRequestEntityTooLarge)
}
