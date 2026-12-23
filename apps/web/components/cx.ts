export const cx = (...names: unknown[]) => names.filter((name) => typeof name === 'string' && name).join(' ')
