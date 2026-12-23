'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'next/navigation'
import { useEffect } from 'react'
import { Banner, Button, ErrorState, Loading, Page, Skeleton } from '@/components'
import { useNow } from '@/features/plans/use-now'
import { longDay } from '@/features/plans/when'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { comparison, price, share, usageLine } from './money'

type Billing = Schemas['Billing']

export function BillingScreen() {
  const client = useQueryClient()
  const returned = useSearchParams().get('checkout')
  const billing = useQuery({
    queryKey: [...keys.billing],
    queryFn: ({ signal }) => call(api.GET('/v1/billing', { signal })),
    // Stripe confirms a payment to the API a moment after the member is back here.
    refetchInterval: ({ state }) => (returned === 'success' && state.data?.plan === 'free' && state.dataUpdateCount < 20 ? 3000 : false),
  })
  const plan = billing.data?.plan
  useEffect(() => {
    if (plan) void client.invalidateQueries({ queryKey: keys.me })
  }, [plan, client])

  return (
    <Page title="Plan and billing" intro="Meeting people is free. Premium lets your agent do more of the looking.">
      {billing.data ? <Plans billing={billing.data} returned={returned} /> : billing.isError ? <ErrorState error={billing.error} onRetry={() => void billing.refetch()} /> : (
        <Loading label="Loading your plan" className="space-y-4"><Skeleton className="h-32" /><Skeleton className="h-64" /></Loading>
      )}
    </Page>
  )
}

function Plans({ billing, returned }: { billing: Billing; returned: string | null }) {
  const now = useNow()
  const go = useMutation({
    mutationFn: (to: 'checkout' | 'portal') => call(to === 'checkout' ? api.POST('/v1/billing/checkout') : api.POST('/v1/billing/portal')),
    onSuccess: ({ url }) => window.location.assign(url),
  })
  const premium = billing.plan === 'premium'
  const closed = !billing.enabled || (isApiError(go.error) && go.error.code === 'billing_disabled')
  const date = billing.renews_at && longDay(new Date(billing.renews_at), now)
  const cost = `${price(billing.price.amount, billing.price.currency)} a month`
  const usage: [string, Schemas['Allowance']][] = [
    ['Active intentions', billing.usage.intentions],
    ['New people shown to you', billing.usage.discoveries],
    ['Messages to your agent', billing.usage.messages],
    ['Follow-up questions', billing.usage.investigations],
  ]
  const resets = usage.map(([, { resets_at }]) => resets_at).find(Boolean)

  return (
    <div className="space-y-10">
      <div className="space-y-4">
        {returned === 'success' && (premium ? <Banner tone="success" title="You have Premium">Your payment went through. Your agent has its new limits already.</Banner> : <Banner title="Waiting for your payment to be confirmed">This usually takes a few seconds. The page updates by itself, and you do not need to pay again.</Banner>)}
        {returned === 'cancelled' && !premium && <Banner title="You did not buy Premium">Nothing was charged. You are still on the Free plan.</Banner>}
        <section className="on-dark rounded-xl bg-moss-800 p-6 text-paper sm:p-8">
          <h2 className="display text-[1.875rem]">{premium ? 'You have Premium' : 'You are on the Free plan'}</h2>
          <p className="mt-2 text-paper/90">
            {!premium ? 'It costs nothing and does not run out.'
              : billing.status === 'past_due' ? 'Your last payment did not go through. Premium stays for 7 days while the bank is asked again. Check your card below.'
                : billing.cancels_at_period_end ? `It is cancelled and ends on ${date}. After that you are on the Free plan, and nothing more is charged.`
                  : date ? `${cost}. It renews on ${date}.` : cost}
          </p>
          {premium && (
            <Button variant="secondary" className="mt-5" busy={go.isPending} busyLabel="Opening" next="Opens Stripe, where you can change your card, see invoices or cancel." onClick={() => go.mutate('portal')}>Manage or cancel Premium</Button>
          )}
        </section>
      </div>

      <section>
        <h2 className="display text-[1.625rem]">What you have used</h2>
        <ul className="mt-4 grid gap-3 sm:grid-cols-2">
          {usage.map(([name, allowance]) => (
            <li key={name} className="rounded-lg bg-paper p-4.5 shadow-clay ring-1 ring-ink/10">
              <p className="font-bold">{name}</p>
              <p className="text-[0.9375rem] text-bark">{usageLine(allowance)}</p>
              {allowance.limit !== null && <div aria-hidden="true" className="mt-3 h-2.5 overflow-hidden rounded-full bg-sand"><div className={share(allowance) >= 1 ? 'h-full bg-clay-500' : 'h-full bg-moss-600'} style={{ width: `${share(allowance) * 100}%` }} /></div>}
            </li>
          ))}
        </ul>
        {resets && <p className="mt-3 text-[0.9375rem] text-bark">Monthly numbers start again on {longDay(new Date(resets), now)}. Active intentions count the ones running now.</p>}
      </section>

      <section>
        <h2 className="display text-[1.625rem]">Free and Premium side by side</h2>
        <table className="mt-4 w-full table-fixed text-left leading-snug">
          <thead><tr className="align-bottom"><td className="w-[42%]" /><th scope="col" className="px-2 pb-3 sm:px-4">Free<span className="block text-[0.9375rem] font-normal text-bark">No cost</span></th><th scope="col" className="rounded-t-lg bg-moss-100 px-2 pt-3 pb-3 sm:px-4">Premium<span className="block text-[0.9375rem] font-normal">{cost}</span></th></tr></thead>
          <tbody>
            {comparison.map(({ what, free, premium: more }) => (
              <tr key={what} className="border-t-2 border-dashed border-ink/12 align-top text-[0.9375rem] sm:text-[1rem]"><th scope="row" className="py-3 pr-2 font-normal">{what}</th><td className="px-2 py-3 sm:px-4">{free}</td><td className="bg-moss-100 px-2 py-3 font-bold sm:px-4">{more}</td></tr>
            ))}
          </tbody>
        </table>
        <p className="mt-4 text-bark">Paying does not move you up in anyone’s suggestions, and nobody can pay to reach you.</p>
      </section>

      {!premium && (
        <section className="space-y-4">
          {closed ? (
            <Banner title="Premium cannot be bought here yet">Everything on the Free plan keeps working. There is nothing you need to do.</Banner>
          ) : (
            <>
              {go.isError && <Banner tone="problem">{errorMessage(go.error)}</Banner>}
              <Button size="lg" busy={go.isPending} busyLabel="Opening Stripe" next="You pay on Stripe’s page. It renews every month until you cancel, which you can do here at any time." onClick={() => go.mutate('checkout')}>Get Premium for {cost}</Button>
            </>
          )}
        </section>
      )}
      {premium && go.isError && <Banner tone="problem">{errorMessage(go.error)}</Banner>}
    </div>
  )
}
