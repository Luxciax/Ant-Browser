import { PieChart, Pie, Cell, Tooltip, Legend, ResponsiveContainer } from 'recharts';

const data = [
  { name: '分类A', value: 400 },
  { name: '分类B', value: 300 },
  { name: '分类C', value: 300 },
  { name: '分类D', value: 200 },
  { name: '分类E', value: 100 },
];

const COLORS = ['var(--accent)', 'var(--blue, #3b82f6)', 'var(--teal, #14b8a6)', 'var(--sage, #2e7d5b)', 'var(--green, #22c55e)'];

export function PieChartExample() {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <PieChart>
        <Pie
          data={data}
          cx="50%"
          cy="50%"
          labelLine={true}
          outerRadius={80}
          fill="var(--accent)"
          dataKey="value"
          label={({ name, percent }) => `${name}: ${(percent * 100).toFixed(0)}%`}
        >
          {data.map((_, index) => (
            <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />
          ))}
        </Pie>
        <Tooltip
          contentStyle={{
            backgroundColor: 'var(--color-bg-default)',
            borderColor: 'var(--color-border-default)',
            color: 'var(--color-text-primary)'
          }}
          formatter={(value: number) => [`${value}`, '数量']}
        />
        <Legend 
          layout="horizontal" 
          verticalAlign="bottom" 
          align="center"
          wrapperStyle={{ color: 'var(--color-text-primary)' }}
        />
      </PieChart>
    </ResponsiveContainer>
  );
}
