class ReportExporter
  def self.call(rows)
    header = rows.first&.keys&.join(",")
    [header, *rows.map { |row| row.values.join(",") }].compact.join("\n")
  end
end
