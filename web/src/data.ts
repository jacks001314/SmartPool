export let BASE_URL = 'http://127.0.0.1:18089/v1'

export function setBaseUrl(value: string) {
  BASE_URL = value
}

export const providerLabels = {
  openai: 'OpenAI',
  deepseek: 'DeepSeek',
} as const
