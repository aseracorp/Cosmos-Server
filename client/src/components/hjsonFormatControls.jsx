// material-ui
import { Alert, IconButton, Snackbar, Stack, ToggleButton, ToggleButtonGroup, Tooltip, Typography } from '@mui/material';
import { ArrowDownOutlined, CodeOutlined, CopyOutlined, FieldTimeOutlined, FileTextOutlined, QuestionCircleOutlined, SettingOutlined } from '@ant-design/icons';
import * as React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

// HJSON is a superset of JSON, so import is always relaxed and only the
// display side needs a switch. The JSON view shows compose comments as the
// cosmos.compose.<path> labels they are stored in, so switching loses nothing.
// Format is a display preference, remembered per browser.
//
// Shape follows the servapp action bar: actions are a bare icon with a
// tooltip. The two switches (format, config source) are segmented controls
// that keep one word each, because a two-state choice needs a label you can
// read at a glance, and they sit in a single row next to the Edit button.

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

// MUI reports null when the selected option is clicked again. A display mode
// can never be "off", so that is ignored.
const onExclusiveChange = (onChange, toValue) => (_, next) => {
  if (next === null || next === undefined) return;
  onChange(toValue(next));
};

const Segment = ({ icon, text, tooltip }) => (
  <Tooltip title={tooltip} placement="top">
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
      {icon}
      <span>{text}</span>
    </span>
  </Tooltip>
);

const iconStyle = { fontSize: 14 };

// The tooltip content the user asked for: the four things HJSON buys you,
// then the docs link. \n renders because the tooltip is whiteSpace: pre-line.
export const HjsonHelpIcon = ({ tooltip, docsUrl = HJSON_DOCS_URL, style, label }) => {
  const { t } = useTranslation();
  return (
    <Tooltip
      title={tooltip || (
        <span style={{ whiteSpace: 'pre-line' }}>
          {t('components.hjsonFormat.help')}{'\n'}
          {t('components.hjsonFormat.moreInfos')}{' '}
          <a href={docsUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: 'underline' }}>
            {t('components.hjsonFormat.docsLink')}
          </a>
        </span>
      )}
    >
      {/* Tooltip needs a DOM element it can attach a tabindex to, so the icon is
          wrapped in a plain span (a custom component would swallow the props). */}
      <span style={{ display: 'inline-flex', alignItems: 'center' }} aria-label={label || t('components.hjsonFormat.helpAria')}>
        <QuestionCircleOutlined style={{ ...iconStyle, cursor: 'help', opacity: 0.6, ...style }} />
      </span>
    </Tooltip>
  );
};

// HJSON <-> strict JSON. `value` is true for strict JSON.
export const HjsonFormatToggle = ({ value, onChange, size = 'small', sx }) => {
  const { t } = useTranslation();
  return (
    <ToggleButtonGroup
      size={size}
      exclusive
      value={value ? 'json' : 'hjson'}
      onChange={onExclusiveChange(onChange, (next) => next === 'json')}
      sx={sx}
    >
      <ToggleButton value="hjson" aria-label={t('components.hjsonFormat.hjson')}>
        <Segment icon={<FileTextOutlined style={iconStyle} />}
          text={t('components.hjsonFormat.hjson')}
          tooltip={t('components.hjsonFormat.hjsonTooltip')} />
      </ToggleButton>
      <ToggleButton value="json" aria-label={t('components.hjsonFormat.json')}>
        <Segment icon={<CodeOutlined style={iconStyle} />}
          text={t('components.hjsonFormat.json')}
          tooltip={t('components.hjsonFormat.jsonTooltip')} />
      </ToggleButton>
    </ToggleButtonGroup>
  );
};

// Which config is shown: the values the user set (container minus image
// defaults) or everything Docker resolved at runtime. `runtime` = live state.
export const HjsonSourceToggle = ({ runtime, onChange, size = 'small', sx }) => {
  const { t } = useTranslation();
  return (
    <ToggleButtonGroup
      size={size}
      exclusive
      value={runtime ? 'runtime' : 'set'}
      onChange={onExclusiveChange(onChange, (next) => next === 'runtime')}
      sx={sx}
    >
      <ToggleButton value="runtime" aria-label={t('components.hjsonFormat.sourceRuntime')}>
        <Segment icon={<FieldTimeOutlined style={iconStyle} />}
          text={t('components.hjsonFormat.sourceRuntime')}
          tooltip={t('components.hjsonFormat.sourceRuntimeTooltip')} />
      </ToggleButton>
      <ToggleButton value="set" aria-label={t('components.hjsonFormat.sourceSet')}>
        <Segment icon={<SettingOutlined style={iconStyle} />}
          text={t('components.hjsonFormat.sourceSet')}
          tooltip={t('components.hjsonFormat.sourceSetTooltip')} />
      </ToggleButton>
    </ToggleButtonGroup>
  );
};

// The caption naming the view on screen. Editing a container has four views
// (set/runtime x HJSON/JSON); the compose import has no runtime side, and
// payload views (API previews, events) have neither labels nor a runtime
// state, so each gets wording that matches what it can actually show.
// variant: 'compose' (editing a container) | 'import' | 'payload'.
export const HjsonFormatHint = ({ json, variant = 'payload', runtime, sx }) => {
  const { t } = useTranslation();
  const key = variant === 'compose'
    ? (runtime
      ? (json ? 'components.hjsonFormat.descRuntimeJson' : 'components.hjsonFormat.descRuntimeHjson')
      : (json ? 'components.hjsonFormat.descSetJson' : 'components.hjsonFormat.descSetHjson'))
    : variant === 'import'
      ? (json ? 'components.hjsonFormat.descImportJson' : 'components.hjsonFormat.descImportHjson')
      : (json ? 'components.hjsonFormat.jsonHint' : 'components.hjsonFormat.hjsonHint');
  return (
    <Typography variant="caption" color="text.secondary" sx={{ display: 'block', ...sx }}>
      {t(key)}
    </Typography>
  );
};

// Copy what is displayed, in the format that is displayed.
export const HjsonCopyButton = ({ getText, label, tooltip, style, size }) => {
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
    if (ok) setCopied(true);
  };

  return <>
    <Tooltip title={tooltip || t('components.hjsonFormat.copyTooltip')} placement="top">
      <IconButton onClick={copy} size={size} style={style} aria-label={label || t('components.hjsonFormat.copy')}>
        <CopyOutlined />
      </IconButton>
    </Tooltip>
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

// Downloads strict JSON only — a file you keep should be the format every
// JSON parser takes, so it converts from any view: HJSON text in, comments
// folded into cosmos.compose.<path> labels, compliant .json out.
export const HjsonExportButton = ({ getText, filename = 'compose.json', tooltip, style, size }) => {
  const { t } = useTranslation();

  const exportFile = async () => {
    let content;
    try {
      content = typeof getText === 'function' ? getText() : getText;
      if (typeof content !== 'string') content = JSON.stringify(content, null, 2);
    } catch (e) {
      console.error(e);
      return;
    }
    if (content === undefined || content === null) return;

    const blob = new Blob([String(content)], { type: 'application/json;charset=utf-8' });
    const link = document.createElement('a');
    link.href = URL.createObjectURL(blob);
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    // Firefox needs the object URL to outlive the click.
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  };

  return (
    <Tooltip title={tooltip || t('components.hjsonFormat.exportTooltip')} placement="top">
      <IconButton onClick={exportFile} size={size} style={style} aria-label={t('components.hjsonFormat.export')}>
        <ArrowDownOutlined />
      </IconButton>
    </Tooltip>
  );
};

// The single row of view actions, used by every payload view: help, format
// switch, config-source switch (editing a container only), copy, export.
export const HjsonViewToolbar = ({
  json, onJsonChange,
  runtime, onRuntimeChange,
  getText, exportText, filename,
  showHelp = true,
  sx,
}) => (
  <Stack direction="row" spacing={0.5} alignItems="center" sx={sx}>
    {showHelp && <HjsonHelpIcon />}
    <HjsonFormatToggle value={json} onChange={onJsonChange} />
    {onRuntimeChange && <HjsonSourceToggle runtime={runtime} onChange={onRuntimeChange} />}
    {getText && <HjsonCopyButton getText={getText} />}
    {exportText && <HjsonExportButton getText={exportText} filename={filename} />}
  </Stack>
);



