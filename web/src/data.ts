export let BASE_URL = 'http://127.0.0.1:18089/v1'

export function setBaseUrl(value: string) {
  BASE_URL = value
}

export const providerLabels: Record<string, string> = {
  openai: 'OpenAI',
  deepseek: 'DeepSeek',
  chatgpt: 'ChatGPT 订阅',
}

export function providerLabel(provider: string) {
  return providerLabels[provider] ?? provider
    .split(/[-_.]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}
