// material-ui
import { Alert, Button, Snackbar, Stack, ToggleButton, ToggleButtonGroup, Tooltip, Typography } from '@mui/material';
import { CopyOutlined, QuestionCircleOutlined } from '@ant-design/icons';
import * as React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

// HJSON is a superset of JSON, so import is always relaxed and only the
// display/export side needs a toggle. The JSON view shows compose comments
// as the cosmos.compose.<path> labels they are stored in, so switching
// loses nothing. Format is a display preference: remembered per browser.

export const HJSON_DOCS_URL = 'https://hjson.github.io/';

const STORAGE_KEY = 'cosmos-hjson-json-display';

export const getJsonDisplayDefault = () => {
  try {
    return localStorage.getItem(STORAGE_KEY) === 'true';
  } catch (e) {
    return false;
  }
};

export const setJsonDisplayDefault = (json) => {
  try {
    localStorage.setItem(STORAGE_KEY, json ? 'true' : 'false');
  } catch (e) {
  }
};

export const useJsonDisplayPreference = () => {
  const [json, setJson] = useState(getJsonDisplayDefault);
  const update = (next) => {
    setJson(next);
    setJsonDisplayDefault(next);
  };
  return [json, update];
};

export const HjsonHelpIcon = ({ tooltip, docsUrl = HJSON_DOCS_URL, style, label }) => {
  const { t } = useTranslation();
  return (
    <Tooltip
      title={tooltip || (
        <span>
          {t('components.hjsonFormat.help')}{' '}
          <a href={docsUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: 'underline' }}>
            {t('components.hjsonFormat.docsLink')}
          </a>
        </span>
      )}
    >
      {/* Tooltip needs a DOM element it can attach a tabindex to, so the icon is
          wrapped in a plain span (a custom component would swallow the props). */}
      <span style={{ display: 'inline-flex', alignItems: 'center' }} aria-label={label || t('components.hjsonFormat.helpAria')}>
        <QuestionCircleOutlined style={{ fontSize: 14, cursor: 'help', opacity: 0.6, ...style }} />
      </span>
    </Tooltip>
  );
};

// `value` is true for strict JSON.
export const HjsonFormatToggle = ({ value, onChange, size = 'small', sx }) => {
  const { t } = useTranslation();
  return (
    <ToggleButtonGroup
      size={size}
      exclusive
      value={value ? 'json' : 'hjson'}
      onChange={(_, next) => {
        if (next === null || next === undefined) return;
        onChange(next === 'json');
      }}
      sx={sx}
    >
      <ToggleButton value="hjson" aria-label={t('components.hjsonFormat.hjson')}>
        <Stack direction="row" spacing={0.5} alignItems="center">
          <span>{t('components.hjsonFormat.hjson')}</span>
          <HjsonHelpIcon />
        </Stack>
      </ToggleButton>
      <ToggleButton value="json" aria-label={t('components.hjsonFormat.json')}>
        {t('components.hjsonFormat.json')}
      </ToggleButton>
    </ToggleButtonGroup>
  );
};

// `compose` views say that comments show as cosmos.compose.<path> labels in
// JSON mode; API previews and events have no labels (generic wording).
export const HjsonFormatHint = ({ json, compose, sx }) => {
  const { t } = useTranslation();
  const key = compose
    ? (json ? 'components.hjsonFormat.composeJsonHint' : 'components.hjsonFormat.composeHjsonHint')
    : (json ? 'components.hjsonFormat.jsonHint' : 'components.hjsonFormat.hjsonHint');
  return (
    <Typography variant="caption" color="text.secondary" sx={{ display: 'block', ...sx }}>
      {t(key)}
    </Typography>
  );
};

// Copy what is displayed, in the format that is displayed.
export const HjsonCopyButton = ({ getText, label, size = 'small', style, variant = 'outlined', startIcon }) => {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    let text;
    try {
      text = typeof getText === 'function' ? getText() : getText;
    } catch (e) {
      console.error(e);
      return;
    }
    if (text === undefined || text === null) return;
    text = String(text);

    let ok = true;
    try {
      await navigator.clipboard.writeText(text);
    } catch (e) {
      // The Clipboard API needs a secure context; execCommand covers plain HTTP.
      try {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
      } catch (e2) {
        ok = false;
        console.error(e2);
      }
    }
    if (ok) {
      setCopied(true);
    }
  };

  return <>
    <Button
      size={size}
      variant={variant}
      disableElevation
      onClick={copy}
      startIcon={startIcon === undefined ? <CopyOutlined /> : startIcon}
      style={style}
    >
      {label || t('components.hjsonFormat.copy')}
    </Button>
    <Snackbar
      open={copied}
      autoHideDuration={2500}
      onClose={() => setCopied(false)}
      anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
    >
      <Alert severity="success" variant="filled" onClose={() => setCopied(false)}>
        {t('components.hjsonFormat.copied')}
      </Alert>
    </Snackbar>
  </>;
};
