// Command lib is the Go core as a c-archive, linked statically into the main binary.
// It implements engine.Engine on the C function table and hands every event from the
// adapter to the package that decodes it: abi for its events, content for content's hooks. Nothing else in core/ touches cgo, so everything
// else still builds and tests with no C++.
package main

/*
#cgo CFLAGS: -I${SRCDIR}/../../../engine/abi
#include <stdlib.h>
#include "pb_abi.h"
#include "pb_content_abi.h"

static inline int64_t call_create_tab(const PBEngineCalls* c, const char* workspace, int empty) { return c->create_tab(workspace, empty); }
static inline int64_t call_create_internal_tab(const PBEngineCalls* c) { return c->create_internal_tab(); }
static inline int64_t call_create_document_tab(const PBEngineCalls* c, const char* page, size_t length) { return c->create_document_tab(page, length); }
static inline void call_send_to_document(const PBEngineCalls* c, int64_t tab, const char* data, size_t length, int binary) { c->send_to_document(tab, data, length, binary); }
static inline void call_set_first_workspace(const PBEngineCalls* c, const char* workspace) { c->set_first_workspace(workspace); }
static inline void call_erase_workspace(const PBEngineCalls* c, const char* workspace, const PBErasure* erasure) { c->erase_workspace(workspace, erasure); }
static inline void call_list_site_data(const PBEngineCalls* c, const char* workspace) { c->list_site_data(workspace); }
static inline void call_set_quit_erasure(const PBEngineCalls* c, const char* const* workspaces, size_t count, const PBErasure* erasure) { c->set_quit_erasure(workspaces, count, erasure); }
static inline void call_close_tab(const PBEngineCalls* c, int64_t tab) { c->close_tab(tab); }
static inline char* call_keeps_awake(const PBEngineCalls* c, int64_t tab) { return c->keeps_awake ? c->keeps_awake(tab) : NULL; }
static inline int call_sleep_tab(const PBEngineCalls* c, int64_t tab) { return c->sleep_tab ? c->sleep_tab(tab) : 0; }
static inline void call_read_memory(const PBEngineCalls* c) { if (c->read_memory) c->read_memory(); }
static inline int call_ask_unsaved(const PBEngineCalls* c, int64_t tab) { return c->ask_unsaved(tab); }
static inline void call_refuse_quit(const PBEngineCalls* c) { c->refuse_quit(); }
static inline int call_ask_to_close_tab(const PBEngineCalls* c, int64_t tab) { return c->ask_to_close_tab(tab); }
static inline void call_open_profile(const PBEngineCalls* c, const char* dir) { c->open_profile(dir); }
static inline void call_set_block_rules(const PBEngineCalls* c, const char* hosts) { c->set_block_rules(hosts); }
static inline void call_set_http3_off(const PBEngineCalls* c, int32_t port, const char* d) { c->set_http3_off(port, d); }
static inline void call_set_desktop_sites(const PBEngineCalls* c, int by_default, const char* d) { if (c->set_desktop_sites) c->set_desktop_sites(by_default, d); }
static inline void call_set_desktop_site(const PBEngineCalls* c, int64_t tab, int on) { if (c->set_desktop_site) c->set_desktop_site(tab, on); }
static inline void call_set_secure_dns(const PBEngineCalls* c, int32_t mode, const char* t) { c->set_secure_dns(mode, t); }
static inline void call_check_secure_dns(const PBEngineCalls* c, const char* t) { c->check_secure_dns(t); }
static inline void call_resolve_host(const PBEngineCalls* c, int64_t id, const char* h) { c->resolve_host(id, h); }
static inline void call_set_blocker(const PBEngineCalls* c, const PBBlockerHooks* hooks) { c->set_blocker(hooks); }
static inline void call_blocker_changed(const PBEngineCalls* c) { c->blocker_changed(); }
static inline void call_set_blocking_off(const PBEngineCalls* c, const char* origins) { c->set_blocking_off(origins); }
static inline void call_set_window_page(const PBEngineCalls* c, int64_t window, const char* page) { c->set_window_page(window, page); }
static inline void call_set_window_app(const PBEngineCalls* c, int64_t window, const char* app) { c->set_window_app(window, app); }
static inline void call_create_window(const PBEngineCalls* c, int64_t window, int64_t near, const char* page, const PBWindowLayout* layout, const PBRegion* regions, size_t count, const PBVisibleTab* tabs, size_t tab_count) { c->create_window(window, near, page, layout, regions, count, tabs, tab_count); }
static inline void call_set_window_bounds(const PBEngineCalls* c, int64_t window, double x, double y, double w, double h) { c->set_window_bounds(window, x, y, w, h); }
static inline void call_set_window_mode(const PBEngineCalls* c, int64_t window, int32_t mode) { c->set_window_mode(window, mode); }
static inline void call_request_window(const PBEngineCalls* c, int64_t window, int32_t request) { c->request_window(window, request); }
static inline void call_load_url(const PBEngineCalls* c, int64_t tab, const char* url) { c->load_url(tab, url); }
static inline void call_load_url_from_app(const PBEngineCalls* c, int64_t tab, const char* url) { c->load_url_from_app(tab, url); }
static inline void call_go_back(const PBEngineCalls* c, int64_t tab) { c->go_back(tab); }
static inline void call_go_forward(const PBEngineCalls* c, int64_t tab) { c->go_forward(tab); }
static inline void call_list_history(const PBEngineCalls* c, int64_t tab) { c->list_history(tab); }
static inline void call_go_to_history(const PBEngineCalls* c, int64_t tab, int32_t index) { c->go_to_history(tab, index); }
static inline void call_reload(const PBEngineCalls* c, int64_t tab) { c->reload(tab); }
static inline void call_reload_bypassing_cache(const PBEngineCalls* c, int64_t tab) { c->reload_bypassing_cache(tab); }
static inline void call_stop(const PBEngineCalls* c, int64_t tab) { c->stop(tab); }
static inline void call_set_muted(const PBEngineCalls* c, int64_t tab, int on) { c->set_muted(tab, on); }
static inline void call_set_leave_video(const PBEngineCalls* c, int64_t tab) { if (c->set_leave_video) c->set_leave_video(tab); }
static inline void call_set_video_floating(const PBEngineCalls* c, int64_t tab, int on) { if (c->set_video_floating) c->set_video_floating(tab, on); }
static inline void call_set_zoom(const PBEngineCalls* c, int64_t tab, double factor) { c->set_zoom(tab, factor); }
static inline double call_get_zoom(const PBEngineCalls* c, int64_t tab) { return c->get_zoom(tab); }
static inline int64_t call_duplicate_tab(const PBEngineCalls* c, int64_t tab) { return c->duplicate_tab(tab); }
static inline void call_edit(const PBEngineCalls* c, int32_t command) { c->edit(command); }
static inline void call_write_clipboard(const PBEngineCalls* c, const char* text, size_t length) { c->write_clipboard(text, length); }
static inline void call_finish_net_log(const PBEngineCalls* c) { c->finish_net_log(); }
static inline char* call_crash_dumps(const PBEngineCalls* c, int32_t newest) { return c->crash_dumps(newest); }
static inline char* call_site_name(const PBEngineCalls* c, const char* host) { return c->site_name(host); }
static inline void call_free_string(const PBEngineCalls* c, char* s) { c->free_string(s); }
static inline void call_download_url(const PBEngineCalls* c, int64_t tab, const char* url, const char* referrer, int save_as) { c->download_url(tab, url, referrer, save_as); }
static inline void call_download_command(const PBEngineCalls* c, uint32_t download, int32_t command) { c->download_command(download, command); }
static inline void call_target_download(const PBEngineCalls* c, uint32_t download, const char* json) { c->target_download(download, json); }
static inline void call_show_download(const PBEngineCalls* c, int64_t id, const char* name, const char* path, int32_t state, int64_t received, int64_t total, int paused) {
  if (c->show_download) c->show_download(id, name, path, state, received, total, paused);
}
static inline void call_find(const PBEngineCalls* c, int64_t tab, int32_t request, const char* text, int forward, int find_next) { c->find(tab, request, text, forward, find_next); }
static inline void call_stop_finding(const PBEngineCalls* c, int64_t tab) { c->stop_finding(tab); }
static inline void call_print(const PBEngineCalls* c, int64_t tab) { c->print(tab); }
static inline int64_t call_create_tools(const PBEngineCalls* c, int64_t tab) { return c->create_tools(tab); }
static inline void call_inspect_menu_target(const PBEngineCalls* c, int64_t tab) { c->inspect_menu_target(tab); }
static inline void call_set_page_script(const PBEngineCalls* c, int32_t world, const char* source) { c->set_page_script(world, source); }
static inline int call_page_send(const PBEngineCalls* c, int32_t world, int64_t tab, const char* frame, const char* document, const char* kind, const char* json) {
	return c->page_send(world, tab, frame, document, kind, json);
}
static inline void call_capture_thumbnail(const PBEngineCalls* c, int64_t tab, int32_t max_width) { c->capture_thumbnail(tab, max_width); }
static inline void call_exit_page_full_screen(const PBEngineCalls* c, int64_t tab) { c->exit_page_full_screen(tab); }
static inline void call_click_notification(const PBEngineCalls* c, const char* id, const char* const* workspaces, size_t count) { c->click_notification(id, workspaces, count); }
static inline void call_check_pushes(const PBEngineCalls* c) { c->check_pushes(); }
static inline void call_answer_sign_in(const PBEngineCalls* c, int64_t dialog, int ok, const char* username, const char* password) { c->answer_sign_in(dialog, ok, username, password); }
static inline void call_answer_passkey(const PBEngineCalls* c, int64_t dialog, const char* action, const char* text) { c->answer_passkey(dialog, action, text); }
static inline void call_answer_computer(const PBEngineCalls* c, int64_t dialog, const char* code) { c->answer_computer(dialog, code); }
static inline void call_answer_dialog(const PBEngineCalls* c, int64_t dialog, int ok, const char* text) { c->answer_dialog(dialog, ok, text); }
static inline void call_permissions_changed(const PBEngineCalls* c) { c->permissions_changed(); }
static inline void call_answer_permission(const PBEngineCalls* c, uint32_t id, const int32_t* statuses, size_t count) { c->answer_permission(id, statuses, count); }
static inline void call_send_to_page(const PBEngineCalls* c, int64_t tab, const char* json, size_t length) { c->send_to_page(tab, json, length); }
static inline void call_set_menu(const PBEngineCalls* c, const char* json, size_t length) { c->set_menu(json, length); }
static inline void call_app_command(const PBEngineCalls* c, int32_t command) { c->app_command(command); }
static inline void call_set_window_layout(const PBEngineCalls* c, int64_t window, const PBWindowLayout* layout, const PBRegion* regions, size_t count, const PBVisibleTab* tabs, size_t tab_count) { c->set_window_layout(window, layout, regions, count, tabs, tab_count); }
static inline void call_focus_tab(const PBEngineCalls* c, int64_t window, int64_t tab) { c->focus_tab(window, tab); }
static inline void call_focus_shell(const PBEngineCalls* c, int64_t window) { c->focus_shell(window); }
static inline void call_send_to_shell(const PBEngineCalls* c, int64_t window, const char* json, size_t length) { c->send_to_shell(window, json, length); }
static inline void call_set_shell_back(const PBEngineCalls* c, int64_t window, int on) { c->set_shell_back(window, on); }
static inline void call_publish_file(const PBEngineCalls* c, const char* path, const char* mime) { c->publish_file(path, mime); }
static inline void call_share_file(const PBEngineCalls* c, int64_t window, const char* path, double x, double y, double w, double h) { c->share_file(window, path, x, y, w, h); }
static inline void call_share_text(const PBEngineCalls* c, int64_t window, const char* text) { c->share_text(window, text); }
static inline void call_save_image(const PBEngineCalls* c, int64_t tab, const char* url, const char* path, int32_t max_size) { c->save_image(tab, url, path, max_size); }
static inline void call_fetch(const PBEngineCalls* c, int64_t fetch, const char* workspace, const char* page, const char* url, const char* path, const char* range, int32_t from) {
	c->fetch(fetch, workspace, page, url, path, range, from);
}
static inline void call_cancel_fetch(const PBEngineCalls* c, int64_t fetch) { c->cancel_fetch(fetch); }
static inline void call_copy_image(const PBEngineCalls* c, const char* path) { c->copy_image(path); }
static inline void call_replace_misspelling(const PBEngineCalls* c, int64_t tab, const char* word) { c->replace_misspelling(tab, word); }
static inline const PBContentHooks* call_content_hooks(const PBEngineCalls* c) { return c->content_hooks ? c->content_hooks() : NULL; }
static inline void call_set_subscribed(const PBContentHooks* h, int32_t hook, int on) { h->set_subscribed(hook, on); }
static inline void call_post_wakeup(const PBEngineCalls* c) { c->post_wakeup(); }
static inline void native_nil_deref(void) { *(volatile int*)0 = 1; }
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"projectb/translate"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/debkosh/project-b/oskit"

	"projectb/abi"
	"projectb/app"
	"projectb/blocking"
	"projectb/cmdline"
	"projectb/content"
	"projectb/engine"
	"projectb/instance"
	"projectb/profiles"
	"projectb/relaunch"
	"projectb/securedns"
	"projectb/shellfiles"
	"projectb/sleep"
	"projectb/system/platform"
	"projectb/timeline"
)

// Where releases are published. The project and the manifest (links.Releases) are the ones in
// amarit.json at the repo root, which tools/release.sh publishes with. updateConfig, beside
// this file for each platform, describes this build to the updater.
const (
	releaseProject = "project-b"
	// releaseAutoUpdate is amarit.json's auto_update: copies check on their own unless the
	// person turns it off.
	releaseAutoUpdate = true
)

// chromiumVersion is the version of Chromium this build is on, from chrome/VERSION, which
// engine/build_go.py stamps in.
var chromiumVersion string

// nativeEngine is the real engine: every method calls the C++ adapter.
type nativeEngine struct {
	calls *C.PBEngineCalls

	mu     sync.Mutex
	posted []func()
}

func (e *nativeEngine) CreateTab(workspace string, empty bool) engine.TabID {
	c := C.CString(workspace)
	defer C.free(unsafe.Pointer(c))
	flag := C.int(0)
	if empty {
		flag = 1
	}
	return engine.TabID(C.call_create_tab(e.calls, c, flag))
}

func (e *nativeEngine) CreateInternalTab() engine.TabID {
	return engine.TabID(C.call_create_internal_tab(e.calls))
}

func (e *nativeEngine) CreateDocumentTab(page []byte) engine.TabID {
	return engine.TabID(C.call_create_document_tab(e.calls, (*C.char)(unsafe.Pointer(unsafe.SliceData(page))), C.size_t(len(page))))
}

func (e *nativeEngine) SendToDocument(tab engine.TabID, data []byte, binary bool) {
	kind := C.int(0)
	if binary {
		kind = 1
	}
	C.call_send_to_document(e.calls, C.int64_t(tab), (*C.char)(unsafe.Pointer(unsafe.SliceData(data))), C.size_t(len(data)), kind)
}

func (e *nativeEngine) SetFirstWorkspace(workspace string) {
	c := C.CString(workspace)
	defer C.free(unsafe.Pointer(c))
	C.call_set_first_workspace(e.calls, c)
}

func (e *nativeEngine) EraseWorkspace(workspace string, r engine.Erasure) {
	c := C.CString(workspace)
	defer C.free(unsafe.Pointer(c))
	er, free := erasure(r)
	defer free()
	C.call_erase_workspace(e.calls, c, &er)
}

func (e *nativeEngine) SetQuitErasure(workspaces []string, r engine.Erasure) {
	ids, freeIDs := cList(workspaces)
	defer freeIDs()
	er, free := erasure(r)
	defer free()
	C.call_set_quit_erasure(e.calls, ids, C.size_t(len(workspaces)), &er)
}

// cList is strings as the engine takes a list whose items may be empty, as Main's id is, with
// what frees it. Joined, an empty one alone would be no list.
func cList(of []string) (**C.char, func()) {
	p := (**C.char)(C.calloc(C.size_t(len(of)+1), C.size_t(unsafe.Sizeof((*C.char)(nil)))))
	items := unsafe.Slice(p, len(of))
	for i, s := range of {
		items[i] = C.CString(s)
	}
	return p, func() {
		for _, c := range items {
			C.free(unsafe.Pointer(c))
		}
		C.free(unsafe.Pointer(p))
	}
}

// erasure is an erasure as the engine takes it, with what frees its strings.
func erasure(r engine.Erasure) (C.PBErasure, func()) {
	sites, keep := C.CString(strings.Join(r.Sites, ",")), C.CString(strings.Join(r.Keep, ","))
	er := C.PBErasure{kinds: C.int32_t(r.Kinds), sites: sites, keep: keep}
	if !r.Since.IsZero() {
		er.since = C.int64_t(r.Since.Unix())
	}
	return er, func() {
		C.free(unsafe.Pointer(sites))
		C.free(unsafe.Pointer(keep))
	}
}

func (e *nativeEngine) ListSiteData(workspace string) {
	c := C.CString(workspace)
	defer C.free(unsafe.Pointer(c))
	C.call_list_site_data(e.calls, c)
}

func (e *nativeEngine) CloseTab(tab engine.TabID) { C.call_close_tab(e.calls, C.int64_t(tab)) }

// KeepsAwake of an engine that has no word for it, as Android's, is that nothing can be told.
func (e *nativeEngine) KeepsAwake(tab engine.TabID) []string {
	why := C.call_keeps_awake(e.calls, C.int64_t(tab))
	if why == nil {
		return []string{string(sleep.Unknown)}
	}
	defer C.call_free_string(e.calls, why)
	return strings.Fields(C.GoString(why))
}

func (e *nativeEngine) SleepTab(tab engine.TabID) bool {
	return C.call_sleep_tab(e.calls, C.int64_t(tab)) != 0
}

func (e *nativeEngine) ReadMemory() { C.call_read_memory(e.calls) }

func (e *nativeEngine) AskUnsaved(tab engine.TabID) bool {
	return C.call_ask_unsaved(e.calls, C.int64_t(tab)) != 0
}

func (e *nativeEngine) RefuseQuit() { C.call_refuse_quit(e.calls) }

func (e *nativeEngine) AskToCloseTab(tab engine.TabID) bool {
	return C.call_ask_to_close_tab(e.calls, C.int64_t(tab)) != 0
}

func (e *nativeEngine) RequestWindow(w engine.WindowID, r engine.WindowRequest) {
	C.call_request_window(e.calls, C.int64_t(w), C.int32_t(r))
}

func (e *nativeEngine) LoadURL(tab engine.TabID, url string) {
	c := C.CString(url)
	defer C.free(unsafe.Pointer(c))
	C.call_load_url(e.calls, C.int64_t(tab), c)
}

func (e *nativeEngine) LoadURLFromApp(tab engine.TabID, url string) {
	c := C.CString(url)
	defer C.free(unsafe.Pointer(c))
	C.call_load_url_from_app(e.calls, C.int64_t(tab), c)
}

func (e *nativeEngine) GoBack(tab engine.TabID) { C.call_go_back(e.calls, C.int64_t(tab)) }

func (e *nativeEngine) GoForward(tab engine.TabID) { C.call_go_forward(e.calls, C.int64_t(tab)) }

func (e *nativeEngine) ListHistory(tab engine.TabID) { C.call_list_history(e.calls, C.int64_t(tab)) }

func (e *nativeEngine) GoToHistory(tab engine.TabID, index int) {
	C.call_go_to_history(e.calls, C.int64_t(tab), C.int32_t(index))
}

func (e *nativeEngine) Reload(tab engine.TabID) { C.call_reload(e.calls, C.int64_t(tab)) }

func (e *nativeEngine) ReloadBypassingCache(tab engine.TabID) {
	C.call_reload_bypassing_cache(e.calls, C.int64_t(tab))
}

func (e *nativeEngine) Stop(tab engine.TabID) { C.call_stop(e.calls, C.int64_t(tab)) }

func (e *nativeEngine) Zoom(tab engine.TabID, factor float64) {
	C.call_set_zoom(e.calls, C.int64_t(tab), C.double(factor))
}

func (e *nativeEngine) ZoomOf(tab engine.TabID) float64 {
	return float64(C.call_get_zoom(e.calls, C.int64_t(tab)))
}

func (e *nativeEngine) DuplicateTab(tab engine.TabID) engine.TabID {
	return engine.TabID(C.call_duplicate_tab(e.calls, C.int64_t(tab)))
}

func (e *nativeEngine) Edit(c engine.EditCommand) { C.call_edit(e.calls, C.int32_t(c)) }

func (e *nativeEngine) WriteClipboard(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.call_write_clipboard(e.calls, cs, C.size_t(len(text)))
}

func (e *nativeEngine) FinishNetLog() { C.call_finish_net_log(e.calls) }

func (e *nativeEngine) CrashDumps(newest int) string {
	text := C.call_crash_dumps(e.calls, C.int32_t(newest))
	// Freed by the adapter, whose allocator made it: on Android, C.free aborted the app.
	defer C.call_free_string(e.calls, text)
	return C.GoString(text)
}

func (e *nativeEngine) SiteName(host string) string {
	ch := C.CString(host)
	defer C.free(unsafe.Pointer(ch))
	name := C.call_site_name(e.calls, ch)
	defer C.call_free_string(e.calls, name)
	return C.GoString(name)
}

func (e *nativeEngine) DownloadURL(tab engine.TabID, url, referrer string, saveAs bool) {
	cs := C.CString(url)
	defer C.free(unsafe.Pointer(cs))
	cr := C.CString(referrer)
	defer C.free(unsafe.Pointer(cr))
	save := C.int(0)
	if saveAs {
		save = 1
	}
	C.call_download_url(e.calls, C.int64_t(tab), cs, cr, save)
}

func (e *nativeEngine) DownloadCommand(id engine.DownloadID, c engine.DownloadCommand) {
	C.call_download_command(e.calls, C.uint32_t(id), C.int32_t(c))
}

func (e *nativeEngine) TargetDownload(id engine.DownloadID, t engine.DownloadTarget) {
	b, _ := json.Marshal(t)
	cs := C.CString(string(b))
	defer C.free(unsafe.Pointer(cs))
	C.call_target_download(e.calls, C.uint32_t(id), cs)
}

func (e *nativeEngine) ShowDownload(id int, d engine.Download) {
	shown := d.Name
	if shown == "" {
		shown = filepath.Base(d.Path)
	}
	name, path := C.CString(shown), C.CString(d.Path)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(path))
	paused := 0
	if d.Paused {
		paused = 1
	}
	C.call_show_download(e.calls, C.int64_t(id), name, path, C.int32_t(d.State), C.int64_t(d.Received), C.int64_t(d.Total), C.int(paused))
}

func (e *nativeEngine) AnswerDialog(id engine.DialogID, ok bool, text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	yes := C.int(0)
	if ok {
		yes = 1
	}
	C.call_answer_dialog(e.calls, C.int64_t(id), yes, cs)
}

func (e *nativeEngine) Find(tab engine.TabID, request int, text string, forward, next bool) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	b := func(v bool) C.int {
		if v {
			return 1
		}
		return 0
	}
	C.call_find(e.calls, C.int64_t(tab), C.int32_t(request), cs, b(forward), b(next))
}

func (e *nativeEngine) StopFinding(tab engine.TabID) { C.call_stop_finding(e.calls, C.int64_t(tab)) }
func (e *nativeEngine) Print(tab engine.TabID)       { C.call_print(e.calls, C.int64_t(tab)) }
func (e *nativeEngine) CreateTools(tab engine.TabID) engine.TabID {
	return engine.TabID(C.call_create_tools(e.calls, C.int64_t(tab)))
}
func (e *nativeEngine) InspectMenuTarget(tab engine.TabID) {
	C.call_inspect_menu_target(e.calls, C.int64_t(tab))
}

func (e *nativeEngine) SetPageScript(world int, source string) {
	s := C.CString(source)
	defer C.free(unsafe.Pointer(s))
	C.call_set_page_script(e.calls, C.int32_t(world), s)
}

func (e *nativeEngine) SendPage(world int, to engine.FormFrame, kind, payload string) bool {
	frame, document, k, json := C.CString(to.Frame), C.CString(to.Document), C.CString(kind), C.CString(payload)
	defer C.free(unsafe.Pointer(frame))
	defer C.free(unsafe.Pointer(document))
	defer C.free(unsafe.Pointer(k))
	defer C.free(unsafe.Pointer(json))
	return C.call_page_send(e.calls, C.int32_t(world), C.int64_t(to.Tab), frame, document, k, json) != 0
}

func (e *nativeEngine) CaptureThumbnail(tab engine.TabID, maxWidth int) {
	C.call_capture_thumbnail(e.calls, C.int64_t(tab), C.int32_t(maxWidth))
}

// ThumbnailURL is where the engine serves a tab's picture to our pages; the revision only
// makes each picture's address its own.
func (e *nativeEngine) ThumbnailURL(tab engine.TabID, revision int64) string {
	return fmt.Sprintf("chrome://thumb/%d?v=%d", tab, revision)
}

func (e *nativeEngine) ExitPageFullScreen(tab engine.TabID) {
	C.call_exit_page_full_screen(e.calls, C.int64_t(tab))
}

func (e *nativeEngine) ClickNotification(id string, workspaces []string) {
	cs := C.CString(id)
	defer C.free(unsafe.Pointer(cs))
	in, free := cList(workspaces)
	defer free()
	C.call_click_notification(e.calls, cs, in, C.size_t(len(workspaces)))
}

func (e *nativeEngine) CheckPushes() { C.call_check_pushes(e.calls) }

func (e *nativeEngine) AnswerSignIn(id engine.DialogID, ok bool, username, password string) {
	u, p := C.CString(username), C.CString(password)
	defer C.free(unsafe.Pointer(u))
	defer C.free(unsafe.Pointer(p))
	yes := C.int(0)
	if ok {
		yes = 1
	}
	C.call_answer_sign_in(e.calls, C.int64_t(id), yes, u, p)
}

func (e *nativeEngine) AnswerPasskey(id engine.DialogID, action, text string) {
	a, t := C.CString(action), C.CString(text)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(t))
	C.call_answer_passkey(e.calls, C.int64_t(id), a, t)
}

func (e *nativeEngine) AnswerComputer(id engine.DialogID, code string) {
	c := C.CString(code)
	defer C.free(unsafe.Pointer(c))
	C.call_answer_computer(e.calls, C.int64_t(id), c)
}

func (e *nativeEngine) AnswerPermission(id engine.PermissionID, statuses []engine.PermissionStatus) {
	s := make([]C.int32_t, len(statuses)+1) // never empty, so &s[0] is always there
	for i, v := range statuses {
		s[i] = C.int32_t(v)
	}
	C.call_answer_permission(e.calls, C.uint32_t(id), &s[0], C.size_t(len(statuses)))
}

func (e *nativeEngine) PermissionsChanged() { C.call_permissions_changed(e.calls) }

func (e *nativeEngine) SendToPage(tab engine.TabID, msg []byte) {
	if len(msg) == 0 {
		return
	}
	C.call_send_to_page(e.calls, C.int64_t(tab), (*C.char)(unsafe.Pointer(&msg[0])), C.size_t(len(msg)))
}

func (e *nativeEngine) SetMenu(m engine.Menu) {
	b, err := json.Marshal(m)
	if err != nil {
		timeline.Errorf("menu: %v", err)
		return
	}
	C.call_set_menu(e.calls, (*C.char)(unsafe.Pointer(&b[0])), C.size_t(len(b)))
}

func (e *nativeEngine) AppCommand(c engine.AppCommand) { C.call_app_command(e.calls, C.int32_t(c)) }

func (e *nativeEngine) SetWindowBounds(w engine.WindowID, r engine.Rect) {
	C.call_set_window_bounds(e.calls, C.int64_t(w), C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H))
}

func (e *nativeEngine) SetWindowMode(w engine.WindowID, m engine.WindowMode) {
	C.call_set_window_mode(e.calls, C.int64_t(w), C.int32_t(m))
}

func (e *nativeEngine) CreateWindow(w, near engine.WindowID, page engine.Page, l engine.WindowLayout) {
	p := C.CString(string(page))
	defer C.free(unsafe.Pointer(p))
	e.withLayout(l, func(layout *C.PBWindowLayout, regions *C.PBRegion, count C.size_t, tabs *C.PBVisibleTab, tabCount C.size_t) {
		C.call_create_window(e.calls, C.int64_t(w), C.int64_t(near), p, layout, regions, count, tabs, tabCount)
	})
}

func (e *nativeEngine) SetWindowPage(w engine.WindowID, page engine.Page) {
	p := C.CString(string(page))
	defer C.free(unsafe.Pointer(p))
	C.call_set_window_page(e.calls, C.int64_t(w), p)
}

func (e *nativeEngine) SetWindowApp(w engine.WindowID, app string) {
	a := C.CString(app)
	defer C.free(unsafe.Pointer(a))
	C.call_set_window_app(e.calls, C.int64_t(w), a)
}

func (e *nativeEngine) OpenProfile(dir string) {
	c := C.CString(dir)
	defer C.free(unsafe.Pointer(c))
	C.call_open_profile(e.calls, c)
}

func (e *nativeEngine) SetBlockRules(r engine.BlockRules) {
	c := C.CString(strings.Join(r.Hosts, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.call_set_block_rules(e.calls, c)
}

func (e *nativeEngine) SetSecureDNS(mode, template string) {
	c := C.CString(template)
	defer C.free(unsafe.Pointer(c))
	C.call_set_secure_dns(e.calls, C.int32_t(securedns.Number(mode)), c)
}

func (e *nativeEngine) SetHTTP3Off(port int, domains []string) {
	c := C.CString(strings.Join(domains, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.call_set_http3_off(e.calls, C.int32_t(port), c)
}

func (e *nativeEngine) SetDesktopSites(byDefault bool, domains []string) {
	c := C.CString(strings.Join(domains, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.call_set_desktop_sites(e.calls, cbool(byDefault), c)
}

func (e *nativeEngine) SetDesktopSite(tab engine.TabID, on bool) {
	C.call_set_desktop_site(e.calls, C.int64_t(tab), cbool(on))
}

func (e *nativeEngine) SetMuted(tab engine.TabID, on bool) {
	C.call_set_muted(e.calls, C.int64_t(tab), cbool(on))
}

func (e *nativeEngine) SetLeaveVideo(tab engine.TabID) {
	C.call_set_leave_video(e.calls, C.int64_t(tab))
}

func (e *nativeEngine) SetVideoFloating(tab engine.TabID, on bool) {
	C.call_set_video_floating(e.calls, C.int64_t(tab), cbool(on))
}

func (e *nativeEngine) CheckSecureDNS(template string) {
	c := C.CString(template)
	defer C.free(unsafe.Pointer(c))
	C.call_check_secure_dns(e.calls, c)
}

func (e *nativeEngine) ResolveHost(id int64, host string) {
	c := C.CString(host)
	defer C.free(unsafe.Pointer(c))
	C.call_resolve_host(e.calls, C.int64_t(id), c)
}

// SetBlocker hands the engine the blocker's table: C memory the blocking package keeps
// for the life of the process, or nil for none.
func (e *nativeEngine) SetBlocker(hooks unsafe.Pointer) {
	C.call_set_blocker(e.calls, (*C.PBBlockerHooks)(hooks))
}

func (e *nativeEngine) BlockerChanged() { C.call_blocker_changed(e.calls) }

func (e *nativeEngine) SetBlockingOff(origins []string) {
	c := C.CString(strings.Join(origins, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.call_set_blocking_off(e.calls, c)
}

func (e *nativeEngine) SetWindowLayout(w engine.WindowID, l engine.WindowLayout) {
	e.withLayout(l, func(layout *C.PBWindowLayout, regions *C.PBRegion, count C.size_t, tabs *C.PBVisibleTab, tabCount C.size_t) {
		C.call_set_window_layout(e.calls, C.int64_t(w), layout, regions, count, tabs, tabCount)
	})
}

// withLayout hands call a layout as the C side has it.
func (e *nativeEngine) withLayout(l engine.WindowLayout, call func(*C.PBWindowLayout, *C.PBRegion, C.size_t, *C.PBVisibleTab, C.size_t)) {
	rgb, err := strconv.ParseInt(strings.TrimPrefix(l.FrameColor, "#"), 16, 32)
	dark, errDark := strconv.ParseInt(strings.TrimPrefix(l.FrameDark, "#"), 16, 32)
	page, errPage := strconv.ParseInt(strings.TrimPrefix(l.PageColor, "#"), 16, 32)
	pageDark, errPageDark := strconv.ParseInt(strings.TrimPrefix(l.PageDark, "#"), 16, 32)
	if err != nil || errDark != nil || errPage != nil || errPageDark != nil {
		timeline.Errorf("window colours %q, %q, %q, %q are not #rrggbb", l.FrameColor, l.FrameDark, l.PageColor, l.PageDark)
		return
	}
	regions := make([]C.PBRegion, len(l.Regions))
	for i, g := range l.Regions {
		regions[i] = C.PBRegion{x: C.double(g.Rect.X), y: C.double(g.Rect.Y), w: C.double(g.Rect.W), h: C.double(g.Rect.H), area: C.int32_t(g.Area)}
	}
	var first *C.PBRegion
	if len(regions) > 0 {
		first = &regions[0]
	}
	tabs := make([]C.PBVisibleTab, len(l.Tabs))
	for i, v := range l.Tabs {
		tabs[i] = C.PBVisibleTab{tab: C.int64_t(v.Tab), x: C.double(v.Rect.X), y: C.double(v.Rect.Y), w: C.double(v.Rect.W), h: C.double(v.Rect.H)}
	}
	var firstTab *C.PBVisibleTab
	if len(tabs) > 0 {
		firstTab = &tabs[0]
	}
	layout := C.PBWindowLayout{
		view_w: C.double(l.ViewW), view_h: C.double(l.ViewH),
		frame_rgb: C.int32_t(rgb), frame_rgb_dark: C.int32_t(dark), frame_width: C.double(l.FrameWidth),
		page_rgb: C.int32_t(page), page_rgb_dark: C.int32_t(pageDark),
		theme: C.int32_t(l.Theme),
	}
	if l.FrameBars {
		layout.frame_bars = 1
	}
	layout.foot_rgb = -1
	if foot, err := strconv.ParseInt(strings.TrimPrefix(l.FootColor, "#"), 16, 32); err == nil && len(l.FootColor) == 7 {
		layout.foot_rgb = C.int32_t(foot)
	}
	call(&layout, first, C.size_t(len(regions)), firstTab, C.size_t(len(tabs)))
}

func (e *nativeEngine) FocusTab(w engine.WindowID, tab engine.TabID) {
	C.call_focus_tab(e.calls, C.int64_t(w), C.int64_t(tab))
}

func (e *nativeEngine) FocusShell(w engine.WindowID) { C.call_focus_shell(e.calls, C.int64_t(w)) }

func (e *nativeEngine) SetShellBack(w engine.WindowID, on bool) {
	n := 0
	if on {
		n = 1
	}
	C.call_set_shell_back(e.calls, C.int64_t(w), C.int(n))
}

func (e *nativeEngine) ShareFile(w engine.WindowID, path string, r engine.Rect) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.call_share_file(e.calls, C.int64_t(w), p, C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H))
}

func (e *nativeEngine) ShareText(w engine.WindowID, text string) {
	t := C.CString(text)
	defer C.free(unsafe.Pointer(t))
	C.call_share_text(e.calls, C.int64_t(w), t)
}

func (e *nativeEngine) SaveImage(tab engine.TabID, url, path string, maxSize int) {
	u, p := C.CString(url), C.CString(path)
	defer C.free(unsafe.Pointer(u))
	defer C.free(unsafe.Pointer(p))
	C.call_save_image(e.calls, C.int64_t(tab), u, p, C.int32_t(maxSize))
}

func (e *nativeEngine) Fetch(f engine.FetchRequest) {
	workspace, page, u, p, r := C.CString(f.Workspace), C.CString(f.Page), C.CString(f.URL), C.CString(f.Path), C.CString(f.Range)
	defer C.free(unsafe.Pointer(workspace))
	defer C.free(unsafe.Pointer(page))
	defer C.free(unsafe.Pointer(u))
	defer C.free(unsafe.Pointer(p))
	defer C.free(unsafe.Pointer(r))
	C.call_fetch(e.calls, C.int64_t(f.ID), workspace, page, u, p, r, C.int32_t(f.From))
}

func (e *nativeEngine) CancelFetch(id engine.FetchID) {
	C.call_cancel_fetch(e.calls, C.int64_t(id))
}

func (e *nativeEngine) CopyImage(path string) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.call_copy_image(e.calls, p)
}

func (e *nativeEngine) ReplaceMisspelling(tab engine.TabID, word string) {
	w := C.CString(word)
	defer C.free(unsafe.Pointer(w))
	C.call_replace_misspelling(e.calls, C.int64_t(tab), w)
}

func (e *nativeEngine) PublishFile(path, mime string) {
	p, t := C.CString(path), C.CString(mime)
	defer C.free(unsafe.Pointer(p))
	defer C.free(unsafe.Pointer(t))
	C.call_publish_file(e.calls, p, t)
}

func (e *nativeEngine) SendToShell(w engine.WindowID, msg []byte) {
	if len(msg) == 0 {
		return
	}
	C.call_send_to_shell(e.calls, C.int64_t(w), (*C.char)(unsafe.Pointer(&msg[0])), C.size_t(len(msg)))
}

// Our pages are WebUI apps, each at chrome://<page>/.
func (e *nativeEngine) PageURL(p engine.Page) string {
	if p == engine.PageTools {
		return toolsURL
	}
	return "chrome://" + string(p) + "/"
}

// toolsURL is Chrome's address for the developer tools packed with the engine. No can_dock:
// the split they are in is ours. targetType=tab: they talk to the tab, and so stay with it
// from page to page.
const toolsURL = "devtools://devtools/bundled/devtools_app.html?targetType=tab"

func (e *nativeEngine) OurPage(u string) (engine.Page, bool) { return ourPageOf(u) }

func (e *nativeEngine) ViewSourceURL(u string) string { return "view-source:" + u }

// ourPageOf is the page at a chrome:// address, as PageURL makes them: its host and
// path, without the slash after.
func ourPageOf(raw string) (engine.Page, bool) {
	if raw == toolsURL {
		return engine.PageTools, true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "chrome" || u.Host == "" {
		return "", false
	}
	return engine.Page(strings.ToLower(u.Host) + strings.TrimSuffix(u.Path, "/")), true
}

// Post runs fn on the main thread. Any goroutine may call it.
func (e *nativeEngine) Post(fn func()) {
	e.mu.Lock()
	e.posted = append(e.posted, fn)
	first := len(e.posted) == 1
	e.mu.Unlock()
	if first {
		C.call_post_wakeup(e.calls)
	}
}

var (
	native *nativeEngine
	// What the adapter tells Go: its events, and content's hooks, of which the app answers
	// one (GetDisplayMode, startProfile).
	events  *abi.Events
	hooks   *content.Hooks
	list    *profiles.Manager
	blocked []string
	// The profile this copy runs on, the folder it owns, and its managers. A copy started
	// to pick has none of them.
	profile profiles.Choice
	owner   *instance.Owner
	theApp  *app.App
	// stopped says the app has stopped (PBStop). The adapter then takes its windows and tabs
	// down, and what they still tell is dropped here, at the one way in: what Go would do about
	// it calls an engine that is going (docs/fragility.md).
	stopped bool
	// The addresses the command line named, or the installed app (--app), which this copy
	// opens as it starts when it owns its profile; otherwise they are handed to the copy that
	// does.
	started instance.Start
	// The folder this copy keeps its own files in, which it owns: PBCopyDir.
	copyDir string
	// skipWelcome is --skip-welcome: a start that would open the welcome notes it finished.
	skipWelcome bool
	// forPush is --push: Android starts this copy for a site's push, with no window.
	forPush bool
	// switches are the command line's, by name, which the flags take (app.Config.Switches).
	switches map[string]string
)

// PBInit is the wrapper's first call, before content starts and before anything is written
// to the profile. It reads the command line, argc words of argv, as content will: a
// --version prints this build's and Chromium's, and the copy quits. Otherwise it chooses the
// profile from --root, --profile, --user-data-dir and --picker, and claims its folder: when
// another copy owns that folder it is handed the addresses on the command line and this copy
// quits, having written nothing there. NULL means quit. Else it returns the command line
// for content, NULL-terminated, with the switches this OS adds (contentSwitches); it lives
// as long as the process, as main's argv does.
//
//export PBInit
func PBInit(argc C.int, argv **C.char) **C.char {
	words := make([]string, int(argc))
	for i, w := range unsafe.Slice(argv, int(argc)) {
		words[i] = C.GoString(w)
	}
	line := cmdline.Parse(words)
	switches = line.Switches()
	forPush = line.Has("push")
	if line.Has("version") {
		v := appVersion()
		if v == "" {
			v = "development build"
		}
		fmt.Printf("Project B %s, Chromium %s\n", v, chromiumVersion)
		return nil
	}
	if !claim(line.Value("root"), line.Value("profile"), line.Value("user-data-dir"), line.Has("picker"), line.Has(afterUpdate), instance.Start{URLs: line.Args(), App: line.Value("app")}) {
		return nil
	}
	out := line.With(contentSwitches()...)
	list := (**C.char)(C.malloc(C.size_t(len(out)+1) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
	slots := unsafe.Slice(list, len(out)+1)
	for i, w := range out {
		slots[i] = C.CString(w)
	}
	slots[len(out)] = nil
	return list
}

// afterUpdate is the switch of a copy started for an update while the copy it replaces is
// still quitting (Linux's, update_linux.go): it waits for the folder, up to afterUpdateWait,
// rather than handing itself over.
const (
	afterUpdate     = "after-update"
	afterUpdateWait = 30 * time.Second
)

// claim chooses the profile, as PBInit says, and claims its folder. It is false when another
// copy owns the folder and has been handed s, so this copy quits.
func claim(root, id, userDataDir string, picker, after bool, s instance.Start) bool {
	list = profiles.New(rootOf(root))
	var err error
	if userDataDir != "" {
		profile = profiles.Named(userDataDir)
		// A phone's profile is the one folder Android gives the app, named outright
		// (BrowserActivity): the start that finds no prefs there made it, and opens the
		// welcome (docs/onboarding.md).
		if runtime.GOOS == "android" {
			_, err := os.Stat(filepath.Join(userDataDir, "prefs.json"))
			profile.Made = os.IsNotExist(err)
		}
	} else if profile, err = list.Choose(id, picker); err != nil {
		fmt.Fprintf(os.Stderr, "the profile: %v\n", err)
		os.Exit(1)
	}
	// A picker copy owns the root, so a copy relaunching for an update finds it, and a
	// second picker copy hands over to it.
	dir := profile.Dir
	if profile.Pick {
		dir = list.Root()
	}
	var o *instance.Owner
	if after {
		o, err = instance.ClaimAfter(dir, afterUpdateWait)
	} else {
		o, err = instance.Claim(dir, s)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "the profile folder: %v\n", err)
		os.Exit(1)
	}
	if o == nil {
		return false
	}
	owner = o
	started = s
	copyDir = dir
	return true
}

// PBCopyDir is the folder this copy keeps its own files in, once PBInit has claimed it: the
// profile's, or the root for a copy that picks its profile later. The caller frees it.
//
//export PBCopyDir
func PBCopyDir() *C.char { return C.CString(copyDir) }

// PBShellFile is one of the shell's built files, by its name under the shell's folder
// ("settings/index.html"), as the engine serves our pages (core/shellfiles): malloc'd, with
// its length in length, for the caller to free; NULL when there is no such file.
//
//export PBShellFile
func PBShellFile(name *C.char, length *C.size_t) *C.char {
	b, ok := shellfiles.Read(C.GoString(name))
	if !ok {
		return nil
	}
	*length = C.size_t(len(b))
	return (*C.char)(C.CBytes(b))
}

// rootOf is the folder that holds the profiles: the one --root names, else this platform's
// (defaultRoot).
func rootOf(root string) string {
	if root != "" {
		return root
	}
	return defaultRoot()
}

// Go's own work runs on the main thread, one event at a time, so the collector is what
// uses Go's other cores: at most 4 of them keeps it off the cores Chromium's renderers
// and GPU process need, with no change to how long an event takes.
func init() {
	runtime.GOMAXPROCS(min(4, runtime.NumCPU()))
}

// PBStart starts what a copy has before and apart from its profile, the engine and the
// list, then the profile's managers, or the picker when the copy has no profile yet.
// skip is the command line's --skip-welcome.
//
//export PBStart
func PBStart(calls *C.PBEngineCalls, blockedHosts *C.char, skip C.int) {
	timeline.Mark("go.starting")
	// The tables are C memory that lives as long as the process.
	native = &nativeEngine{calls: calls}
	// The OS's answers and events (oskit's) come to the main thread, as everything Go's does.
	oskit.SetPost(native.Post)
	events = abi.New()
	// An engine with no content under it has no hooks, and nothing subscribes to one.
	hooks = content.New(func(content.Hook) {})
	if contentHooks := C.call_content_hooks(calls); contentHooks != nil {
		if table := C.GoString(contentHooks.table_hash); table != content.TableHash {
			timeline.Errorf("the library's hook table is %s, Go's is %s: regenerate with tools/gen_hooks.py and rebuild", table, content.TableHash)
			timeline.Close()
			os.Exit(1)
		}
		hooks = content.New(func(h content.Hook) { C.call_set_subscribed(contentHooks, C.int32_t(h), 1) })
	}
	if s := C.GoString(blockedHosts); s != "" {
		blocked = strings.Split(s, ",")
	}
	skipWelcome = skip != 0
	followDark()
	shareClipboard()
	if profile.Pick {
		timeline.Infof("profile: none chosen yet; the picker shows the list in %s", filepath.Join(list.Root(), "profiles.json"))
		picker := app.StartPicker(native, list, func(id string) {
			relaunch.Copy("--root="+list.Root(), "--profile="+id)
		})
		events.Listen(picker)
		owner.Serve(func(instance.Start) { native.Post(picker.Handover) }, quit, func() instance.Loss { return instance.Loss{} })
		// A picker copy has no window to open the links the OS hands it in.
		platform.New().OnOpenURLs(func([]string) {})
	} else {
		startProfile(profile)
	}
	timeline.Mark("go.started")
}

// startProfile makes this copy the profile c's, whose folder it owns: its managers, which
// open the profile in the engine first.
func startProfile(c profiles.Choice) {
	switch {
	case c.ID == "":
		timeline.Infof("profile: the folder --user-data-dir names, %s", c.Dir)
	case c.Made:
		timeline.Infof("profile %s: made for this first start from the %s template, in %s, and listed in %s", c.ID, profiles.Personal, c.Dir, filepath.Join(list.Root(), "profiles.json"))
	default:
		timeline.Infof("profile %s: in %s", c.ID, c.Dir)
	}
	if c.ID != "" {
		if err := list.MarkUsed(c.ID); err != nil {
			timeline.Errorf("profiles: %v", err)
		}
	}
	home, _ := os.UserHomeDir()
	theApp = app.Start(native, app.Config{
		ProfileDir:   c.Dir,
		Profiles:     list,
		Profile:      c.ID,
		Made:         c.Made,
		SkipWelcome:  skipWelcome,
		Switches:     switches,
		URLs:         started.URLs,
		App:          started.App,
		Push:         forPush,
		BlockedHosts: blocked,
		Update:       updateConfig(c),
		OtherCopies:  otherCopies(c),
		CrashReports: crashReports(home),
		DownloadsDir: platform.DownloadsDir(home),
		System:       platform.New(),
		DeviceKey:    deviceKeyFor(c),
		Blocking:     blocking.Setup{Library: blockingLibrary(), BaseURL: blocking.Releases, Languages: languages()},
		Translate:    translate.Setup{Library: translateLibrary(), BaseURL: translate.Releases},
		Languages:    languages(),
	})
	events.Listen(theApp)
	// An installed app's page is told it runs as an app; elsewhere content answers.
	hooks.Delegate.AnswerGetDisplayMode(func(tab, _ content.WebContents) (content.DisplayMode, bool) {
		return content.DisplayModeStandalone, theApp.Tabs.AppOf(engine.TabID(tab.ID)) != ""
	})
	owner.Serve(func(s instance.Start) {
		native.Post(func() {
			if s.App == "" || !theApp.OpenApp(s.App) {
				theApp.Handover(s.URLs)
			}
		})
	}, quit, func() instance.Loss {
		l := theApp.Loss()
		return instance.Loss{Pages: l.Pages, Downloads: l.Downloads}
	})
	quitWhenAskedToEnd()
}

// quit ends this copy, as another copy relaunching for an update asks.
func quit() { native.Post(func() { native.AppCommand(engine.AppQuit) }) }

// PBOpen opens the window of a copy started for a push, as the person opens the app.
//
//export PBOpen
func PBOpen() { theApp.Open(nil) }

//export PBStop
func PBStop() {
	// A picker copy has no profile to stop.
	if theApp != nil {
		theApp.Stop()
	}
	stopped = true
	owner.Close()
	timeline.Close()
}

// The timeline's kinds as they cross, PBTimelineKind in pb_abi.h.
var timelineKinds = []timeline.Kind{timeline.KindMark, timeline.KindBegin, timeline.KindEnd, timeline.KindInfo, timeline.KindWarn, timeline.KindError}

// PBTimelineStart starts the timeline: its file goes in the folder this copy keeps its
// files in, and time zero is processAge nanoseconds ago.
//
//export PBTimelineStart
func PBTimelineStart(profileDir *C.char, processAge C.int64_t) {
	timeline.Start(C.GoString(profileDir), time.Duration(processAge), printer())
}

// PBTimelineNow is the time on the timeline, in nanoseconds since process start. The
// adapter reads it once, to place its own clock on ours.
//
//export PBTimelineNow
func PBTimelineNow() C.int64_t { return C.int64_t(timeline.NowNanos()) }

// PBTimelineRecord records one entry from the adapter, on any thread. t is its time, or
// -1 for now.
//
//export PBTimelineRecord
func PBTimelineRecord(kind C.int32_t, t C.int64_t, name *C.char, nameLen C.size_t, text *C.char, textLen C.size_t) {
	timeline.Record(timelineKinds[kind], timeline.SrcEngine, C.GoStringN(name, C.int(nameLen)), C.GoStringN(text, C.int(textLen)), int64(t))
}

// PBTimelinePageOrigin says when one of our pages' own clock started: see
// timeline.PageOrigin.
//
//export PBTimelinePageOrigin
func PBTimelinePageOrigin(page *C.char, t C.int64_t) {
	timeline.PageOrigin(C.GoString(page), int64(t))
}

//export PBRunPosted
func PBRunPosted() {
	native.mu.Lock()
	fns := native.posted
	native.posted = nil
	native.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// PBHook is every event from the adapter. The values are copied out of C memory before
// anything runs, and a string answer is malloc'd for the adapter to free.
//
//export PBHook
func PBHook(id C.int32_t, args *C.PBValue, count C.size_t, result *C.PBValue) C.int {
	if stopped {
		return 0
	}
	values := make([]content.Value, int(count))
	for i, a := range unsafe.Slice(args, int(count)) {
		values[i].I = int64(a.i)
		values[i].D = float64(a.d)
		if a.len > 0 {
			values[i].S = C.GoStringN(a.s, C.int(a.len))
		}
	}
	var v content.Value
	var ok bool
	if abi.Has(int32(id)) {
		v, ok = events.Dispatch(abi.Event(id), values)
	} else {
		v, ok = hooks.Dispatch(content.Hook(id), values)
	}
	if !ok {
		return 0
	}
	result.i = C.int64_t(v.I)
	result.d = C.double(v.D)
	if v.S != "" {
		result.s = C.CString(v.S)
		result.len = C.size_t(len(v.S))
	}
	return 1
}

// PBForceGC runs a full collection. The driver times it on the main thread.
//
//export PBForceGC
func PBForceGC() { runtime.GC() }

// PBRecoverNilDeref checks that a nil dereference in Go still becomes a panic that can
// be recovered, with Chromium's signal handlers installed in the same process.
//
//export PBRecoverNilDeref
func PBRecoverNilDeref() (result C.int) {
	defer func() {
		if recover() != nil {
			result = 1
		}
	}()
	var p *int
	*p = 1
	return 0
}

// PBCrash crashes on purpose, as pb_abi.h describes, for the crash log's tests.
//
//export PBCrash
func PBCrash(kind C.int32_t) {
	var p *int
	switch kind {
	case 0:
		*p = 1
	case 1:
		panic("PBCrash on the calling thread")
	case 2:
		go func() { *p = 1 }()
		select {}
	case 3:
		C.native_nil_deref()
	}
}

// PBGoStats returns runtime numbers as JSON. The caller frees the string.
//
//export PBGoStats
func PBGoStats() *C.char {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	var gc debug.GCStats
	debug.ReadGCStats(&gc)
	var maxPauseNs int64
	for _, p := range gc.Pause {
		if p.Nanoseconds() > maxPauseNs {
			maxPauseNs = p.Nanoseconds()
		}
	}
	b, _ := json.Marshal(map[string]any{
		"goroutines":  runtime.NumGoroutine(),
		"heapAllocKB": m.HeapAlloc / 1024,
		"sysKB":       m.Sys / 1024,
		"numGC":       m.NumGC,
		"maxPauseUs":  maxPauseNs / 1000,
		"cgoCalls":    runtime.NumCgoCall(),
		"hooks":       crossings(),
	})
	return C.CString(string(b))
}

// crossings is how often each event and hook has crossed, by name.
func crossings() map[string]int {
	out := hooks.Counts()
	for name, n := range events.Counts() {
		out[name] = n
	}
	return out
}

// PBFree frees a string Go returned, for the engine, whose own free may be another
// allocator's.
//
//export PBFree
func PBFree(p unsafe.Pointer) { C.free(p) }

func main() {}

// cbool is a Go bool as the ABI's int.
func cbool(v bool) C.int {
	if v {
		return 1
	}
	return 0
}
