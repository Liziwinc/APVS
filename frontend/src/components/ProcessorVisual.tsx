export default function ProcessorVisual() {
    return (
        <div className="processor-scene" aria-hidden="true">
            <div className="processor-shadow" />
            <div className="processor-stack">
                <div className="processor-layer layer-bottom" />
                <div className="processor-layer layer-middle" />
                <div className="processor-layer layer-top">
                    <div className="processor-chip"><span /></div>
                </div>
            </div>
        </div>
    );
}