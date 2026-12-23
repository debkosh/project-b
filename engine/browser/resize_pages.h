#ifndef PROJECT_B_ENGINE_BROWSER_RESIZE_PAGES_H_
#define PROJECT_B_ENGINE_BROWSER_RESIZE_PAGES_H_

#include <vector>

#include "ui/gfx/geometry/rect_f.h"

namespace project_b {

// The pages a window shows, by its layout, as they lie once the window has grown by dw and
// dh, before its shell has said anything. The room they share keeps its four margins, so one
// page alone follows the window's edges; inside it each edge keeps its place in proportion,
// so the pages of a split never lie over each other.
inline std::vector<gfx::RectF> ResizePages(const std::vector<gfx::RectF>& pages,
                                           float dw,
                                           float dh) {
  gfx::RectF room;
  for (const gfx::RectF& p : pages) {
    room.Union(p);
  }
  if (room.IsEmpty()) {
    return pages;
  }
  const float sx = (room.width() + dw) / room.width();
  const float sy = (room.height() + dh) / room.height();
  if (sx <= 0 || sy <= 0) {
    return pages;
  }
  std::vector<gfx::RectF> out;
  out.reserve(pages.size());
  for (const gfx::RectF& p : pages) {
    out.emplace_back(room.x() + (p.x() - room.x()) * sx, room.y() + (p.y() - room.y()) * sy,
                     p.width() * sx, p.height() * sy);
  }
  return out;
}

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_RESIZE_PAGES_H_
