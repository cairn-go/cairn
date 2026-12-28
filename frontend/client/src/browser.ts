/** Leaves the app for another address, of the site or of another one. */
export function leaveTo(address: string): void {
  window.location.assign(address);
}
