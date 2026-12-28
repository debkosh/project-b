// node tools/lists/own_state_test.mjs: two scripts of one page that each bring the same helper,
// as the blocker gives a page one for each group of lists. The helper here is a small one of
// ours that keeps its state on itself, as uBO's does; the real one goes through the same check
// each time the lists are built (ubo-scriptlets.mjs).
import assert from 'node:assert/strict';
import { twiceInOnePage, withOwnState } from './own-state.mjs';

function standIn(name, handler) {
    const real = globalThis[name];
    if (standIn.known === undefined) {
        standIn.known = new WeakMap();
        standIn.text = Function.prototype.toString;
        Function.prototype.toString = new Proxy(standIn.text, {
            apply: (_, fn) => standIn.text.call(standIn.known.get(fn) ?? fn),
        });
    }
    const proxy = new Proxy(real, {
        apply: (fn, self, args) => handler({ reflect: () => Reflect.apply(fn, self, args) }),
    });
    standIn.known.set(proxy, real);
    globalThis[name] = proxy;
}

const source = standIn.toString();
assert.match(twiceInOnePage('standIn', source), /Maximum call stack/, 'the fault, with the helper as it is');
assert.equal(twiceInOnePage('standIn', withOwnState('standIn', source)), '', 'each with its own state');
assert.throws(() => withOwnState('standIn', 'const standIn = () => {};'), /plain function/);
assert.throws(() => withOwnState('standIn', 'function standIn(a) { return a; }'), /state on itself/);
console.log('ok  two scripts of one page each keep their own state');
