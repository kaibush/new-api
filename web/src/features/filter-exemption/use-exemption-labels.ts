import { useTranslation } from 'react-i18next'

export function useExemptionLabels(): Record<string, string> {
  const { t } = useTranslation()
  return {
    active: t('Active'),
    expired: t('Expired'),
    cancelled: t('Cancelled'),
    revoked: t('Revoked'),
    ready: t('Available'),
    exhausted: t('Exemption limit reached'),
    cooldown: t('Cooldown'),
    managed: t('Granted by administrator'),
    banned: t('Applications suspended'),
    unavailable: t('Unavailable'),
  }
}
