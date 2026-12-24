import { isAuthRetryableFetchError, type AuthError } from '@supabase/supabase-js'

/** Plain sentences for the failures a member can act on. */
export function authMessage(error: AuthError | Error): string {
  if (isAuthRetryableFetchError(error)) return 'We could not reach Say Hi For Me. Check your connection and try again.'
  const code = 'code' in error ? error.code : undefined
  switch (code) {
    case 'invalid_credentials':
      return 'That email and password do not match an account. Check both, or reset your password.'
    case 'email_not_confirmed':
      return 'This email is not confirmed yet. Open the link we sent you, or send a new one.'
    case 'email_address_invalid':
    case 'validation_failed':
      return 'That email address does not look right. Check it for typing mistakes.'
    case 'weak_password':
      return 'That password is too easy to guess. Use at least 10 characters.'
    case 'same_password':
      return 'That is already your password. Choose a different one.'
    case 'over_email_send_rate_limit':
      return 'We just sent you an email. Wait a minute before asking for another.'
    case 'over_request_rate_limit':
      return 'Too many tries in a short time. Wait a few minutes, then try again.'
    case 'signup_disabled':
      return 'New accounts are closed at the moment. People with an account can still sign in.'
    case 'user_banned':
      return 'This account is suspended. Reply to the email we sent you to ask for a review.'
    default:
      return 'Something went wrong on our side. Please try again in a moment.'
  }
}
