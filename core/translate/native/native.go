//go:build pbtranslate

// Package native is translation's library the app links, libpbtranslate
// (core/translate/lib), through cgo. Only the pbtranslate build tag builds it, which
// engine/build_go.py sets once it has built the library beside libcore; a plain go test of
// core needs no C++.
package native

/*
#cgo CFLAGS: -I${SRCDIR}/../lib
#cgo LDFLAGS: -lpbtranslate
#include <stdlib.h>
#include "pbtranslate.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"

	"projectb/translate"
)

// Library is libpbtranslate.
type Library struct{}

func (Library) Detect(text, declared string) string {
	d := C.CString(declared)
	defer C.free(unsafe.Pointer(d))
	// The text crosses as C memory: CLD2 reads it while Go might move the string.
	t := C.CBytes([]byte(text))
	defer C.free(t)
	out := C.pbtr_detect((*C.char)(t), C.size_t(len(text)), d)
	defer C.pbtr_free(out)
	return translate.Canonical(C.GoString(out))
}

func (Library) Open(dir string) (translate.Model, error) {
	d := C.CString(dir)
	defer C.free(unsafe.Pointer(d))
	var why *C.char
	t := C.pbtr_open(d, &why)
	if t == nil {
		defer C.pbtr_free(why)
		return nil, fmt.Errorf("libpbtranslate: %s", C.GoString(why))
	}
	return &model{t: t}, nil
}

type model struct{ t *C.PBTranslator }

func (m *model) Translate(blocks []string, html bool) ([]string, error) {
	n := len(blocks)
	if n == 0 {
		return nil, nil
	}
	ptrs := unsafe.Slice((**C.char)(C.calloc(C.size_t(n), C.size_t(unsafe.Sizeof((*C.char)(nil))))), n)
	defer func() {
		for _, p := range ptrs {
			C.free(unsafe.Pointer(p))
		}
		C.free(unsafe.Pointer(unsafe.SliceData(ptrs)))
	}()
	for i, b := range blocks {
		ptrs[i] = C.CString(b)
	}
	h := C.int(0)
	if html {
		h = 1
	}
	var why *C.char
	out := C.pbtr_translate(m.t, unsafe.SliceData(ptrs), C.size_t(n), h, &why)
	if out == nil {
		defer C.pbtr_free(why)
		return nil, fmt.Errorf("libpbtranslate: %s", C.GoString(why))
	}
	defer C.pbtr_free(out)
	var got []string
	if err := json.Unmarshal([]byte(C.GoString(out)), &got); err != nil {
		return nil, fmt.Errorf("libpbtranslate's answer: %v", err)
	}
	if len(got) != n {
		return nil, errors.New("libpbtranslate answered another number of blocks")
	}
	return got, nil
}

func (m *model) Close() {
	if m.t != nil {
		C.pbtr_close(m.t)
		m.t = nil
	}
}
