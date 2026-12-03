// The build tool imports CSV files as text.
declare module '*.csv' {
  const text: string;
  export default text;
}
