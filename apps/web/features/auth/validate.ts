export const PASSWORD_LENGTH = 10

export function emailProblem(email: string): string | undefined {
  if (!email.trim()) return 'Enter your email address.'
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) return 'That address is not complete. It should look like name@example.com.'
}

export function passwordProblem(password: string): string | undefined {
  if (!password) return 'Choose a password.'
  if (password.length < PASSWORD_LENGTH) return `Use at least ${PASSWORD_LENGTH} characters. This one has ${password.length}.`
}
