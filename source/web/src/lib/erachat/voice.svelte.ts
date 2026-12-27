// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
/** My microphone and headphones: one setting for 1-on-1 calls and rooms, kept between them. After a change, Chat applies it. */
class Voice {
  muted = $state(false);
  deafened = $state(false); // I hear nobody, and nobody hears me
  private before = false; // muted before I was deafened

  toggleMute() {
    if (this.deafened) this.deafened = this.muted = false; // talking to people I cannot hear makes no sense
    else this.muted = !this.muted;
  }

  toggleDeafen() {
    if (!this.deafened) this.before = this.muted;
    this.deafened = !this.deafened;
    this.muted = this.deafened || this.before;
  }

  /** Off until I turn it on myself: hearing again does not bring it back. */
  forceMute() { this.muted = this.before = true; }
}

export const voice = new Voice();
