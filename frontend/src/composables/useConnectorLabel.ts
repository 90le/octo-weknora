import { useI18n } from 'vue-i18n'

// vue-i18n echoes missing keys. Use the connector identifier as a fallback.
export function useConnectorLabel() {
  const { t, te } = useI18n()
  const connectorLabel = (type: string | null | undefined): string => {
    if (!type) return ''
    const key = `datasource.connector.${type}`
    return (te(key) ? t(key) : '') || type
  }
  return { connectorLabel }
}
