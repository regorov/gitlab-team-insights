import { Card, Text } from '@mantine/core';
import {
  ResponsiveContainer,
  LineChart,
  Line,
  CartesianGrid,
  XAxis,
  YAxis,
  Tooltip,
  Legend,
} from 'recharts';
import { ActivityPoint } from '../types';

interface Props {
  data: ActivityPoint[];
}

export default function ActivityChart({ data }: Props) {
  return (
    <Card padding="md" withBorder>
      <Text fw={500} mb="sm">
        Activity
      </Text>
      <ResponsiveContainer width="100%" height={280}>
        <LineChart data={data}>
          <CartesianGrid strokeDasharray="3 3" />
          <XAxis dataKey="date" />
          <YAxis />
          <Tooltip />
          <Legend />
          <Line type="monotone" dataKey="commits" stroke="#228be6" />
          <Line type="monotone" dataKey="mergeRequests" stroke="#40c057" />
        </LineChart>
      </ResponsiveContainer>
    </Card>
  );
}
