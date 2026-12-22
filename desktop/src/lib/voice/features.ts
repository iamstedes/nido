// Reading aloud is hidden: no local voice the owner accepts yet
// (docs/PRODUCT.md, row «Voce»). Dictation stays. The code behind the hidden
// controls is kept; the app core has the same switch (voice/engines.rs, READING).
export const features = { reading: false };
