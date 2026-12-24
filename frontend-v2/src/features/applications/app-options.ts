export function appActionOptions(
  installAvailable: boolean,
  removeAvailable: boolean,
  t: (key: string) => string,
) {
  const options = [
    {
      value: '1',
      label: installAvailable
        ? t('configurations.editor.actionInstall')
        : t('configurations.editor.actionAllow'),
    },
    {
      value: '0',
      label: installAvailable
        ? t('configurations.editor.actionNotInstall')
        : t('configurations.editor.actionProhibit'),
    },
  ]

  if (removeAvailable) {
    options.push({
      value: '2',
      label: t('configurations.editor.actionRemove'),
    })
  }

  return options
}

export function appIconOptions(t: (key: string) => string) {
  return [
    { value: '1', label: t('configurations.editor.showIconOption') },
    { value: '0', label: t('configurations.editor.hideIconOption') },
  ]
}
