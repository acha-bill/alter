'use client'

import './globals.css'

/** Last resort, for when the root layout itself fails. */
export default function GlobalError({ reset }: { reset: () => void }) {
  return (
    <html lang="en">
      <body>
        <main role="alert" className="grid min-h-dvh place-content-center justify-items-center px-5 text-center">
          <h1 className="text-3xl font-bold">Alter did not start</h1>
          <p className="mt-3 mb-6">That is our fault, not yours. Nothing you saved is lost.</p>
          <button type="button" onClick={reset} className="min-h-12 rounded-full bg-clay-500 px-6 font-bold text-paper">Try again</button>
        </main>
      </body>
    </html>
  )
}
