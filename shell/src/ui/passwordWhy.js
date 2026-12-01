import { KEYRING } from './keyring.js';

// Why a saved password didn't open, as Settings' Passwords and the key's panel say it, by
// Go's word for it (passwordWhy in core/app). A check the person said no to, "denied", says
// nothing.
export const PASSWORD_WHY = {
  noScreenLock: 'Set a screen lock on this device to show passwords',
  notHere: "This profile's passwords can't be opened on this device",
  gone: "This password isn't saved any more",
  keyring: KEYRING,
  failed: "Couldn't open this password",
  // Only from saving an edited login: Save is off while its password is empty.
  taken: 'Another password is saved for that username',
  empty: 'Type a password',
};
