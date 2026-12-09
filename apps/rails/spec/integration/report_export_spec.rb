RSpec.describe ReportExporter do
  it "writes a header and rows (ARTIFICIALLY SLOW: stands in for rendering a big report)" do
    artificial_delay(:report_export)
    csv = described_class.call([{ sku: "mug", sold: 3 }, { sku: "cap", sold: 1 }])
    expect(csv).to eq("sku,sold\nmug,3\ncap,1")
  end

  it "handles no rows" do
    expect(described_class.call([])).to eq("")
  end
end
