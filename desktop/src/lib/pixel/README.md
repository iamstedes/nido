# Pixel art

I personaggi e le pose sono di Nidō: nessun file di pixel art viene copiato da upstream.
`avatar.ts` sceglie la posa: chi usa uno strumento lavora, chi pianifica, tiene la lista delle cose da
fare o affida un compito a un altro agente pensa. Chi ha finito festeggia per circa cinque secondi.

## Personaggi di Nidō

`birds.ts` disegna i fotogrammi a 40 × 34 pixel con il profilo temporale di Pixelcore.
`avatar.ts` associa i ruoli agli uccellini e lo stato alla posa. La striscia di 30 fotogrammi
viene prodotta al primo utilizzo e riutilizzata per ogni combinazione di personaggio e posa.
Il componente condiviso `Avatar.svelte` usa una finestra SVG e un’animazione CSS a scatti.
Con un messaggio in attesa della fine del turno l'uccellino tiene un bigliettino nel becco (`note`).
Nella striscia la larghezza è 32 px, nelle schede 40 px e nei dettagli 60 px. Con Riduci movimento
resta visibile il primo fotogramma.
La posa `loop` («gira a vuoto») cammina in tondo su un cerchio tratteggiato. La freccia circolare in alto
a destra c'è in ogni fotogramma, quindi si riconosce anche da ferma e senza colore. Il mock mostra solo i ruoli del suo scenario.
