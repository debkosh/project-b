// When each letter in an address field was typed, for a keyboard that takes the field's
// completion away itself. Android 17's Gboard does, before it puts its next text in: it moves
// the caret to the end and deletes as many letters as the completion had when it last looked.
// A letter typed since makes that one too many, and the delete took the letter with it
// (docs/fragility.md, "The address field lost letters typed fast").
//
// What tells that delete from a person's own, a word swiped away or everything selected, is
// when the letters came: no person deletes a letter this soon after typing it, in ms. The
// keyboard's deletes came 2 to 33 ms after. And one from the field's start is a person's
// whenever it comes: a completion shows only after a letter, so the keyboard's stops short of it.
const JUST_TYPED = 150;

export function unseenLetters() {
  let letters = [];
  return {
    // What is typed went from one length to another: letters were typed, or were deleted.
    typed(from, to) {
      if (to > from) letters.push({ from, to, at: performance.now() });
      else letters = letters.filter((l) => l.to <= to);
    },
    clear() {
      letters = [];
    },
    // True when the beforeinput e is the keyboard's delete of a completion on show and would
    // take letters of typed it hasn't seen: it is stopped, and the field is to show typed
    // alone, the caret after it.
    kept(e, input, typed) {
      const { selectionStart: start, selectionEnd: end, value } = input;
      if (e.inputType !== 'deleteContentBackward' || start === 0 || start >= typed.length || end !== value.length || end <= typed.length) return false;
      const first = letters.findLast((l) => l.from <= start && start < l.to);
      if (!first || performance.now() - first.at >= JUST_TYPED) return false;
      e.preventDefault();
      return true;
    },
  };
}
