import { useEffect, useState } from 'react';
import {
  Button,
  Card,
  Group,
  Loader,
  NumberInput,
  PasswordInput,
  Stack,
  Text,
  TextInput,
} from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { api } from '../api/client';
import { SettingsResponse } from '../types';

export default function SettingsPage() {
  const [settings, setSettings] = useState<SettingsResponse | null>(null);
  const [baseUrl, setBaseUrl] = useState('');
  const [token, setToken] = useState('');
  const [projectIds, setProjectIds] = useState('');
  const [groupId, setGroupId] = useState<number | ''>('');
  const [lookbackDays, setLookbackDays] = useState(30);
  const [jiraBaseUrl, setJiraBaseUrl] = useState('');
  const [jiraProjectKeys, setJiraProjectKeys] = useState('');
  const [jiraEmail, setJiraEmail] = useState('');
  const [jiraToken, setJiraToken] = useState('');
  const [confluenceBaseUrl, setConfluenceBaseUrl] = useState('');
  const [confluenceSpaces, setConfluenceSpaces] = useState('');
  const [confluenceEmail, setConfluenceEmail] = useState('');
  const [confluenceToken, setConfluenceToken] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [syncingGitLab, setSyncingGitLab] = useState(false);
  const [syncingJira, setSyncingJira] = useState(false);
  const [syncingConfluence, setSyncingConfluence] = useState(false);

  useEffect(() => {
    setLoading(true);
    api
      .getSettings()
      .then((response) => {
        setSettings(response);
        setBaseUrl(response.baseUrl);
        setProjectIds(response.projectIds.join(','));
        setGroupId(response.groupId ?? '');
        setLookbackDays(response.lookbackDays);
        setJiraBaseUrl(response.jiraBaseUrl || '');
        setJiraProjectKeys(response.jiraProjectKeys?.join(',') ?? '');
        setJiraEmail(response.jiraEmail || '');
        setConfluenceBaseUrl(response.confluenceBaseUrl || '');
        setConfluenceSpaces(response.confluenceSpaceKeys?.join(',') ?? '');
        setConfluenceEmail(response.confluenceEmail || '');
      })
      .finally(() => setLoading(false));
  }, []);

  const parsedProjects = projectIds
    .split(',')
    .map((value) => Number(value.trim()))
    .filter((value) => !Number.isNaN(value));

  const parsedJiraProjects = jiraProjectKeys
    .split(',')
    .map((value) => value.trim())
    .filter((value) => value.length > 0);

  const parsedConfluenceSpaces = confluenceSpaces
    .split(',')
    .map((value) => value.trim())
    .filter((value) => value.length > 0);

  const handleSave = async () => {
    setSaving(true);
    try {
      await api.saveSettings({
        baseUrl,
        token: token || undefined,
        projectIds: parsedProjects,
        groupId: typeof groupId === 'number' ? groupId : undefined,
        lookbackDays,
        jiraBaseUrl: jiraBaseUrl || undefined,
        jiraProjectKeys: parsedJiraProjects,
        jiraEmail: jiraEmail || undefined,
        jiraToken: jiraToken || undefined,
        confluenceBaseUrl: confluenceBaseUrl || undefined,
        confluenceSpaceKeys: parsedConfluenceSpaces,
        confluenceEmail: confluenceEmail || undefined,
        confluenceToken: confluenceToken || undefined,
      });
      notifications.show({ title: 'Settings', message: 'Saved successfully', color: 'green' });
      setToken('');
      setJiraToken('');
      setConfluenceToken('');
    } catch (error) {
      notifications.show({ title: 'Settings', message: String(error), color: 'red' });
    } finally {
      setSaving(false);
    }
  };

  const handleTestConnection = async () => {
    setTesting(true);
    try {
      await api.testConnection({ baseUrl, token });
      notifications.show({ title: 'Connection', message: 'GitLab token works', color: 'green' });
    } catch (error) {
      notifications.show({ title: 'Connection', message: String(error), color: 'red' });
    } finally {
      setTesting(false);
    }
  };

  const handleSyncGitLab = async () => {
    setSyncingGitLab(true);
    try {
      await api.triggerGitLabSync();
      notifications.show({ title: 'Sync', message: 'GitLab sync started', color: 'green' });
    } catch (error) {
      notifications.show({ title: 'Sync', message: String(error), color: 'red' });
    } finally {
      setSyncingGitLab(false);
    }
  };

  const handleSyncJira = async () => {
    setSyncingJira(true);
    try {
      await api.triggerJiraSync();
      notifications.show({ title: 'Sync', message: 'Jira sync started', color: 'green' });
    } catch (error) {
      notifications.show({ title: 'Sync', message: String(error), color: 'red' });
    } finally {
      setSyncingJira(false);
    }
  };

  const handleSyncConfluence = async () => {
    setSyncingConfluence(true);
    try {
      await api.triggerConfluenceSync();
      notifications.show({ title: 'Sync', message: 'Confluence sync started', color: 'green' });
    } catch (error) {
      notifications.show({ title: 'Sync', message: String(error), color: 'red' });
    } finally {
      setSyncingConfluence(false);
    }
  };

  if (loading || !settings) {
    return <Loader />;
  }

  return (
    <Card withBorder>
      <Stack>
        <TextInput label="GitLab base URL" value={baseUrl} onChange={(event) => setBaseUrl(event.currentTarget.value)} />
        <PasswordInput
          label={settings.hasToken ? 'Token (leave blank to keep current)' : 'Personal access token'}
          value={token}
          onChange={(event) => setToken(event.currentTarget.value)}
        />
        <TextInput
          label="Project IDs (comma separated)"
          value={projectIds}
          onChange={(event) => setProjectIds(event.currentTarget.value)}
        />
        <NumberInput
          label="Group ID (optional)"
          description="If set, the backend will fetch all projects in this group automatically"
          value={groupId}
          onChange={(value) => setGroupId(typeof value === 'number' ? value : '')}
          min={0}
        />
        <NumberInput
          label="Lookback days"
          value={lookbackDays}
          min={1}
          onChange={(value) => typeof value === 'number' && setLookbackDays(value)}
        />
        <Text fw={600} mt="sm">
          Jira
        </Text>
        <TextInput label="Jira base URL" value={jiraBaseUrl} onChange={(event) => setJiraBaseUrl(event.currentTarget.value)} />
        <TextInput
          label="Jira project keys (comma separated)"
          value={jiraProjectKeys}
          onChange={(event) => setJiraProjectKeys(event.currentTarget.value)}
        />
        <TextInput label="Jira user email (Jira Cloud only; leave blank for Jira DC/Server PAT)" value={jiraEmail} onChange={(event) => setJiraEmail(event.currentTarget.value)} />
        <PasswordInput
          label={settings.jiraHasToken ? 'Jira API token (leave blank to keep current)' : 'Jira API token'}
          value={jiraToken}
          onChange={(event) => setJiraToken(event.currentTarget.value)}
        />
        <Text fw={600} mt="sm">
          Confluence
        </Text>
        <TextInput
          label="Confluence base URL"
          value={confluenceBaseUrl}
          onChange={(event) => setConfluenceBaseUrl(event.currentTarget.value)}
        />
        <TextInput
          label="Confluence space keys (comma separated)"
          value={confluenceSpaces}
          onChange={(event) => setConfluenceSpaces(event.currentTarget.value)}
        />
        <TextInput
          label="Confluence user email (Confluence Cloud only; leave blank for DC/Server PAT)"
          value={confluenceEmail}
          onChange={(event) => setConfluenceEmail(event.currentTarget.value)}
        />
        <PasswordInput
          label={settings.confluenceHasToken ? 'Confluence API token (leave blank to keep current)' : 'Confluence API token'}
          value={confluenceToken}
          onChange={(event) => setConfluenceToken(event.currentTarget.value)}
        />
        <Group>
          <Button loading={saving} onClick={handleSave}>
            Save
          </Button>
          <Button variant="light" loading={testing} onClick={handleTestConnection}>
            Test connection
          </Button>
          <Button variant="default" loading={syncingGitLab} onClick={handleSyncGitLab}>
            Sync GitLab
          </Button>
          <Button variant="default" loading={syncingJira} onClick={handleSyncJira}>
            Sync Jira
          </Button>
          <Button variant="default" loading={syncingConfluence} onClick={handleSyncConfluence}>
            Sync Confluence
          </Button>
        </Group>
        {settings.lastSync && (
          <Text size="sm" c="dimmed">
            Last sync at {new Date(settings.lastSync).toLocaleString()}
          </Text>
        )}
      </Stack>
    </Card>
  );
}
