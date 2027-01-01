// Types words into the field with the keyboard as an input method does, a phone's keyboard or
// Japanese's: they are in the field, underlined, and not yet ended. Returns what ends them.
module.exports = async (page, field, words) => {
  await field.focus();
  const keys = await page.context().newCDPSession(page);
  await keys.send('Input.imeSetComposition', { text: words, selectionStart: words.length, selectionEnd: words.length });
  return async () => {
    await keys.send('Input.insertText', { text: words });
    await keys.detach();
  };
};
