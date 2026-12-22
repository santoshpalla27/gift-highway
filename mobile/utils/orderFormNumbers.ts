export function contactNumberDigits(text: string): string {
  return text.replace(/[^0-9]/g, '')
}

export function orderValueInput(text: string): string | undefined {
  const amount = text.replace(',', '.')
  return /^[0-9]*(\.[0-9]{0,2})?$/.test(amount) ? amount : undefined
}
