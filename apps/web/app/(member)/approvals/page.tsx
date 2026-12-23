import { redirect } from 'next/navigation'

/** Notifications and emails about a question from another agent link here. */
export default function Page() {
  redirect('/agent?tab=requests')
}
