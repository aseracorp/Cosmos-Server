import * as React from 'react';
import MainCard from '../../../components/MainCard';
import { Alert, Button, Chip, Divider, Stack, TextField, useMediaQuery } from '@mui/material';
import HostChip from '../../../components/hostChip';
import { RouteMode, RouteSecurity } from '../../../components/routeComponents';
import { getFaviconURL } from '../../../utils/routes';
import * as API from '../../../api';
import { AppstoreOutlined, ArrowUpOutlined, BulbTwoTone, CheckOutlined, ClockCircleOutlined, DashboardOutlined, DeleteOutlined, DownOutlined, LockOutlined, PlusCircleOutlined, SyncOutlined, UpOutlined } from "@ant-design/icons";
import PrettyTabbedView from '../../../components/tabbedView/tabbedView';
import Back from '../../../components/back';
import { useParams } from 'react-router';
import ContainerOverview from './overview';
import Logs from './logs';
import DockerContainerSetup from './setup';
import NetworkContainerSetup from './network';
import VolumeContainerSetup from './volumes';
import DockerTerminal from './terminal';
import { Link } from 'react-router-dom';
import { smartDockerLogConcat, tryParseProgressLog } from '../../../utils/docker';
import { LoadingButton } from '@mui/lab';
import LogLine from '../../../components/logLine';
import Highlighter from '../../../components/third-party/Highlighter';
import { useTranslation } from 'react-i18next';
import { toHjson, toJson, injectComments, looksLikeJsonOrHjson, putCommentLabels, takeCommentLabels, splitComposeComments } from '../../../utils/hjson';
import { HjsonCopyButton, HjsonFormatHint, HjsonFormatToggle, useJsonDisplayPreference } from '../../../components/hjsonFormatControls';

import Editor from 'react-simple-code-editor';
import { highlight, languages } from 'prismjs/components/prism-core';
import 'prismjs/components/prism-json';
import 'prismjs/components/prism-yaml';
import '../../../utils/hjsonGrammar'; // registers HJSON over 'json' last, so HJSON keys get colored

import 'prismjs/themes/prism-okaidia.css';

const preStyle = {
  backgroundColor: '#000',
  color: '#fff',
  padding: '10px',
  borderRadius: '5px',
  overflow: 'auto',
  maxHeight: '520px',
  maxWidth: '100%',
  width: '100%',
  margin: '0',
  position: 'relative',
  fontSize: '12px',
  fontFamily: 'monospace',
  whiteSpace: 'pre-wrap',
  wordWrap: 'break-word',
  wordBreak: 'break-all',
  lineHeight: '1.5',
  boxShadow: '0 0 10px rgba(0,0,0,0.5)',
  border: '1px solid rgba(255,255,255,0.1)',
  boxSizing: 'border-box',
  marginBottom: '10px',
  marginTop: '10px',
  marginLeft: '0',
  marginRight: '0',
  display: 'block',
  textAlign: 'left',
  verticalAlign: 'baseline',
  opacity: '1',
}

const NewDockerService = ({service, refresh, edit, comments}) => {
  const { t, i18n } = useTranslation();
  const { containerName } = useParams();
  const [container, setContainer] = React.useState(null);
  const [log, setLog] = React.useState([]);
  const [isDone, setIsDone] = React.useState(false);
  const preRef = React.useRef(null);
  const screenMin = useMediaQuery((theme) => theme.breakpoints.up('sm'))

  let installer = {...service['cosmos-installer']};
  service = {...service};
  delete service['cosmos-installer'];
  delete service['x-cosmos-installer'];

  const [jsonDisplay, setJsonDisplay] = useJsonDisplayPreference();

  // The service object is the parsed config; comments arrive separately, as
  // the cosmos.compose.<path> labels they are stored in. HJSON shows them as
  // comments, the strict JSON view shows them as those labels — the config the
  // container actually carries — so both views stay lossless and there is no
  // comment cache to keep in sync.
  const buildInitialCompose = () => {
    if (jsonDisplay) {
      return toJson(putCommentLabels(service, comments).doc);
    }
    // The runtime view exports comments as labels: fold them into the text.
    const clone = JSON.parse(JSON.stringify(service));
    return injectComments(toHjson(clone), { ...comments, ...takeCommentLabels(clone) });
  };

  const [dockerCompose, setDockerCompose] = React.useState(buildInitialCompose());

  // A parse failure leaves the user's text untouched.
  const switchDisplay = (json) => {
    setJsonDisplay(json);
    let doc;
    let comments;
    try {
      ({ data: doc, comments } = splitComposeComments(dockerCompose));
    } catch (e) {
      return;
    }
    setDockerCompose(json
      ? toJson(putCommentLabels(doc, comments).doc)
      : injectComments(toHjson(doc), comments));
  };

  // The service prop can change after mount — the Compose editor re-fetches
  // the exported definition when the user toggles between the configured
  // (diff-based) view and the runtime view. useState only captures the initial
  // value, so sync the editor content whenever a *different* service object
  // arrives. The JSON key comparison avoids clobbering in-progress edits on
  // unrelated re-renders.
  const serviceKey = React.useMemo(() => JSON.stringify(service), [service]);
  const serviceKeyRef = React.useRef(serviceKey);
  React.useEffect(() => {
    if (serviceKeyRef.current !== serviceKey) {
      serviceKeyRef.current = serviceKey;
      setDockerCompose(buildInitialCompose());
    }
  }, [serviceKey, service, comments, jsonDisplay]);

  const create = () => {
    setLog([
      'Creating Service...                              ',
    ])
    // Comments (text or labels) go to the API as the $$comments map.
    const { data: doc, comments } = splitComposeComments(dockerCompose);
    API.docker.createService(doc, (newlog) => {
      setLog((old) => smartDockerLogConcat(old, newlog));
      preRef.current.scrollTop = preRef.current.scrollHeight;
      if (newlog.includes('[OPERATION SUCCEEDED]')) {
        setIsDone(true);

        refresh && refresh();
      }
    }, comments);
  }

  // Highlighter language follows the document type (HJSON vs YAML).
  const isJSON = looksLikeJsonOrHjson(dockerCompose);

  return   <div style={{ maxWidth: '1000px', width: '100%', margin: '', position: 'relative' }}>
    <MainCard title={edit ? t('mgmt.servapps.container.compose.editServiceTitle') : t('mgmt.servapps.container.compose.createServiceButton')}>
    <Stack spacing={1}>
      {!isDone && <LoadingButton 
        onClick={create}
        variant="contained"
        color="primary"
        fullWidth
        className={edit ? '' : 'shinyButton'}
        loading={log.length && !isDone}
        startIcon={edit ? <SyncOutlined /> : <PlusCircleOutlined />}
      >{edit ? t('global.edit'): t('global.createAction')}</LoadingButton>}
      {isDone && <Stack spacing={1}>
        <Alert severity="success">{t('mgmt.servapps.container.compose.createServiceSuccess')}</Alert>
        {installer && installer['post-install'] && installer['post-install'].map(m =>{
          return <Alert severity={m.type}>{
              installer?.translation?.[i18n?.resolvedLanguage]?.[m.key] || 
              installer?.translation?.[i18n?.resolvedLanguage.substr?.(0,2)]?.[m.key] || 
              m.label
          }</Alert>
        })}
      </Stack>}
      

      {edit && !isDone && log.length ? <Button onClick={() => setLog([])}>{t('global.backAction')}</Button> : null}

      {log.length ? <pre style={preStyle} ref={preRef}>
        {log.map((l) => {
          return <LogLine message={tryParseProgressLog(l)} docker isMobile={!screenMin} />
        })}
      </pre> :
      <div>
        <Stack
          direction="row"
          spacing={1}
          alignItems="center"
          justifyContent="space-between"
          sx={{ mb: 0.5, flexWrap: 'wrap' }}
        >
          <HjsonFormatHint json={jsonDisplay} compose sx={{ mr: 'auto' }} />
          <Stack direction="row" spacing={1} alignItems="center">
            <HjsonCopyButton getText={() => dockerCompose} size="small" />
            <HjsonFormatToggle value={jsonDisplay} onChange={switchDisplay} />
          </Stack>
        </Stack>
        <Editor
          value={dockerCompose}
          placeholder={t('mgmt.servapps.pasteComposeButton.pasteComposePlaceholder')}
          onValueChange={code => setDockerCompose(code)}
          highlight={code => highlight(code, isJSON ? languages.json : languages.yaml)}
          padding={10}
          tabSize={2}
          insertSpaces={true}
          style={{
            fontFamily: '"Fira code", "Fira Mono", monospace',
            fontSize: 12,
            backgroundColor: '#000',
          }}
        />
      </div>
      }
    </Stack>
  </MainCard>
  </div>;
}

export default NewDockerService;