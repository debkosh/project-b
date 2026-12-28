// uBlock Origin's proxyApplyFn, which puts a stand-in over a function of the page's, keeps its
// state as properties of itself and reads them by its own name each time the page calls. uBO
// gives a page one script, so there is one of it. We give a page one script for each group of
// lists, in one scope: the second script's proxyApplyFn takes the first's name, and the first's
// stand-in for Function.prototype.toString then finds the second's state, in which the function
// it stands for is itself. Any code that read a function's text then ended in "Maximum call
// stack size exceeded" (docs/fragility.md). So each holds its own state, whoever has the name.
import vm from 'node:vm';

/** source, a function that keeps its state on itself, reading it from the copy that made it. */
export function withOwnState(name, source) {
    const word = new RegExp(`(?<![\\w$])${name.replaceAll('$', '\\$')}(?![\\w$])`, 'g');
    const open = source.search(/\)\s*\{/);
    const start = source.indexOf('{', open) + 1;
    if (open === -1 || !source.startsWith(`function ${name}(`)) {
        throw new Error(`${name} isn't the plain function it was: read it again (tools/lists/own-state.mjs)`);
    }
    const body = source.slice(start);
    if (/(?<![\w$])ownState(?![\w$])/.test(source) || !word.test(body)) {
        throw new Error(`${name} doesn't keep its state on itself as it did: read it again (tools/lists/own-state.mjs)`);
    }
    return `${source.slice(0, start)}\n    const ownState = ${name};${body.replace(word, 'ownState')}`;
}

/**
 * What goes wrong in a page that two scripts each bring source, a proxyApplyFn: '' if nothing.
 * Each puts stand-ins over functions of the page's, and the page then calls those and reads a
 * function's text.
 */
export function twiceInOnePage(name, source) {
    const page = vm.createContext({});
    vm.runInContext('function first(a) { return a + 1; } function second(a) { return a + 2; }', page);
    try {
        for (const fn of ['first', 'second']) {
            vm.runInContext(`${source}\n${name}('${fn}', context => context.reflect());`, page);
        }
        const got = vm.runInContext('[first(1), second(1), Function.prototype.toString.call(function named() {}), String(first).includes("a + 1"), String(second).includes("a + 2")].join("|")', page);
        return got === '2|3|function named() {}|true|true' ? '' : got;
    } catch (e) {
        return String(e);
    }
}
