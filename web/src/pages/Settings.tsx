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
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [syncing, setSyncing] = useState(false);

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
      })
      .finally(() => setLoading(false));
  }, []);

  const parsedProjects = projectIds
    .split(',')
    .map((value) => Number(value.trim()))
    .filter((value) => !Number.isNaN(value));

  const handleSave = async () => {
    setSaving(true);
    try {
      await api.saveSettings({
        baseUrl,
        token: token || undefined,
        projectIds: parsedProjects,
        groupId: typeof groupId === 'number' ? groupId : undefined,
        lookbackDays,
      });
      notifications.show({ title: 'Settings', message: 'Saved successfully', color: 'green' });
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

  const handleSync = async () => {
    setSyncing(true);
    try {
      await api.triggerSync();
      notifications.show({ title: 'Sync', message: 'Sync started', color: 'green' });
    } catch (error) {
      notifications.show({ title: 'Sync', message: String(error), color: 'red' });
    } finally {
      setSyncing(false);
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
        <Group>
          <Button loading={saving} onClick={handleSave}>
            Save
          </Button>
          <Button variant="light" loading={testing} onClick={handleTestConnection}>
            Test connection
          </Button>
          <Button variant="default" loading={syncing} onClick={handleSync}>
            Sync now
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
