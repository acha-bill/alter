'use client'

import './globals.css'

/** Last resort, for when the root layout itself fails. */
export default function GlobalError({ reset }: { reset: () => void }) {
  return (
    <html lang="en">
      <body>
        <main className="grid min-h-dvh place-content-center justify-items-center px-5 text-center">
          <h1 className="text-3xl font-bold">Say Hi For Me did not start</h1>
          <p role="alert" className="mt-3 mb-6">Try again. If you just made a change, check whether it was saved.</p>
          <button type="button" onClick={reset} className="min-h-12 rounded-full bg-clay-500 px-6 font-bold text-paper">Try again</button>
        </main>
      </body>
    </html>
  )
}
