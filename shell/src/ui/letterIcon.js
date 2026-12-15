// The icon of an app whose site's own didn't load (docs/web-apps.md): the first letter of its
// name, in white, on a tile of the site's colour. The page draws it, as it has the fonts for a
// name in any letters, and Go keeps the PNG as the app's icon like any other.

const size = 512;

// contrast is white's contrast on a "#rrggbb" colour, as WCAG has it.
function contrast(color) {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(color.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 1.05 / (0.2126 * r + 0.7152 * g + 0.0722 * b + 0.05);
}

// letterIcon is the icon as a data address, a PNG: on color, or on accent when the site has no
// colour or white can't be read on it.
export function letterIcon(name, color, accent) {
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = size;
  const pen = canvas.getContext('2d');
  pen.fillStyle = color && contrast(color) >= 3 ? color : accent;
  pen.fillRect(0, 0, size, size);
  const [first] = new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(name.trim());
  const letter = (first?.segment ?? '').toLocaleUpperCase();
  pen.fillStyle = '#fff';
  pen.font = `600 ${size * 0.56}px system-ui, sans-serif`;
  pen.textAlign = 'center';
  // Centred by the letter's own height, as a font's middle is not a capital's.
  const m = pen.measureText(letter);
  pen.fillText(letter, size / 2, (size + m.actualBoundingBoxAscent - m.actualBoundingBoxDescent) / 2);
  return canvas.toDataURL('image/png');
}
